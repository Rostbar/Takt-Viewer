//go:build android && cgo

package main

/*
#include <jni.h>
#include <stdlib.h>

static const char* readText(JNIEnv* env, jstring input) {
    return (*env)->GetStringUTFChars(env, input, NULL);
}
static void releaseText(JNIEnv* env, jstring input, const char* value) {
    (*env)->ReleaseStringUTFChars(env, input, value);
}
static jbyteArray reply(JNIEnv* env, const char* data, int length) {
    jbyteArray result = (*env)->NewByteArray(env, length);
    if (result != NULL) {
        (*env)->SetByteArrayRegion(env, result, 0, length, (const jbyte*)data);
    }
    return result;
}
*/
import "C"

import (
	"encoding/binary"
	"net/http"
	"net/http/httptest"
	"runtime"
	"runtime/debug"
	"strings"
	"sync"
	"unsafe"
)

var phoneCities Cities
var phoneInit sync.Once

func readJava(env *C.JNIEnv, input C.jstring) string {
	value := C.readText(env, input)
	if value == nil {
		return ""
	}
	defer C.releaseText(env, input, value)
	return C.GoString(value)
}

//export Java_de_rostbar_takt_MainActivity_initialize
func Java_de_rostbar_takt_MainActivity_initialize(env *C.JNIEnv, _ C.jclass, dir C.jstring) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	phoneInit.Do(func() {
		loads = make(chan struct{}, 1)
		debug.SetMemoryLimit(1280 << 20)
		debug.SetGCPercent(50)
		runtime.GOMAXPROCS(min(runtime.GOMAXPROCS(0), 4))
		phoneCities = newCities(readJava(env, dir))
	})
}

//export Java_de_rostbar_takt_MainActivity_active
func Java_de_rostbar_takt_MainActivity_active(env *C.JNIEnv, _ C.jclass, active, extra C.jboolean) {
	skipLocalPredictions.Store(extra == 0)
	pausePredictions.Store(active == 0)
}

// The Android WebView calls the same handlers as the desktop browser. No
// listening socket is needed. The first two bytes carry the HTTP status.
//
//export Java_de_rostbar_takt_MainActivity_query
func Java_de_rostbar_takt_MainActivity_query(env *C.JNIEnv, _ C.jclass, url C.jstring) C.jbyteArray {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	uri := readJava(env, url)
	req, err := http.NewRequest(http.MethodGet, uri, nil)
	recorder := httptest.NewRecorder()
	if err != nil || !strings.HasPrefix(uri, "/api/") || len(uri) > 8192 {
		http.Error(recorder, "Invalid request", http.StatusBadRequest)
	} else {
		phoneCities.api(recorder, req)
	}
	data := make([]byte, recorder.Body.Len()+2)
	binary.BigEndian.PutUint16(data, uint16(recorder.Code))
	copy(data[2:], recorder.Body.Bytes())
	return C.reply(env, (*C.char)(unsafe.Pointer(&data[0])), C.int(len(data)))
}

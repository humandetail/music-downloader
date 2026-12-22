package main

/*
#cgo LDFLAGS: -framework CoreAudio -framework CoreFoundation
#include <CoreAudio/CoreAudio.h>
#include <CoreFoundation/CoreFoundation.h>
#include <stdlib.h>

static AudioObjectPropertyAddress output = {kAudioHardwarePropertyDefaultOutputDevice,kAudioObjectPropertyScopeGlobal,0};
static AudioDeviceID currentOutput(void){
 AudioDeviceID device=0;
 UInt32 size=sizeof(device);
 AudioObjectGetPropertyData(kAudioObjectSystemObject,&output,0,NULL,&size,&device);
 return device;
}
static UInt32 currentSource(AudioDeviceID device){
 AudioObjectPropertyAddress source={kAudioDevicePropertyDataSource,kAudioObjectPropertyScopeOutput,0};
 UInt32 value=0,size=sizeof(value);
 AudioObjectGetPropertyData(device,&source,0,NULL,&size,&value);
 return value;
}
static OSStatus selectOutput(AudioDeviceID id){
 return AudioObjectSetPropertyData(kAudioObjectSystemObject,&output,0,NULL,sizeof(id),&id);
}
static AudioDeviceID *outputs(UInt32 *count){
 AudioObjectPropertyAddress list={kAudioHardwarePropertyDevices,kAudioObjectPropertyScopeGlobal,0};
 UInt32 size=0;
 if(AudioObjectGetPropertyDataSize(kAudioObjectSystemObject,&list,0,NULL,&size))return NULL;
 AudioDeviceID *ids=malloc(size);
 if(AudioObjectGetPropertyData(kAudioObjectSystemObject,&list,0,NULL,&size,ids)){free(ids);return NULL;}
 *count=size/sizeof(AudioDeviceID);
 return ids;
}
static int deviceName(AudioDeviceID id,char *name,int length){
 AudioObjectPropertyAddress streams={kAudioDevicePropertyStreams,kAudioObjectPropertyScopeOutput,0};
 UInt32 size=0;
 if(AudioObjectGetPropertyDataSize(id,&streams,0,NULL,&size)||!size)return 0;
 AudioObjectPropertyAddress label={kAudioObjectPropertyName,kAudioObjectPropertyScopeGlobal,0};
 CFStringRef value=NULL;
 size=sizeof(value);
 if(AudioObjectGetPropertyData(id,&label,0,NULL,&size,&value)||!value)return 0;
 int ok=CFStringGetCString(value,name,length,kCFStringEncodingUTF8);
 CFRelease(value);
 return ok;
}
*/
import "C"
import (
	"errors"
	"fmt"
	"unsafe"
)

func outputID() uint32 { return uint32(C.currentOutput()) }
func (d *Desktop) Route() string {
	id := C.currentOutput()
	return fmt.Sprintf("%d/%d", id, C.currentSource(id))
}

type Device struct {
	ID      int    `json:"id"`
	Name    string `json:"name"`
	Current bool   `json:"current"`
}

func (d *Desktop) Devices() []Device {
	var count C.UInt32
	ids := C.outputs(&count)
	defer C.free(unsafe.Pointer(ids))
	current := C.currentOutput()
	list := []Device{}
	for _, id := range unsafe.Slice(ids, int(count)) {
		var name [512]C.char
		if C.deviceName(id, &name[0], 512) != 0 {
			list = append(list, Device{int(id), C.GoString(&name[0]), id == current})
		}
	}
	return list
}
func (d *Desktop) Output(id int) error {
	if C.selectOutput(C.AudioDeviceID(id)) != 0 {
		return errors.New("切换系统输出失败")
	}
	return nil
}

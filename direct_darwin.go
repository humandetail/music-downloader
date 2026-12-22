package main

/*
#cgo LDFLAGS: -framework AudioToolbox -framework CoreAudio
#include <AudioToolbox/AudioToolbox.h>
#include <CoreAudio/CoreAudio.h>
#include <unistd.h>
#include <stdatomic.h>
#include <stdlib.h>

typedef struct {
 AudioDeviceID id;
 AudioQueueRef q;
 AudioQueueBufferRef buffers[4];
 atomic_int queued, busy[4];
 int frames, stride, started, hog;
 Float64 original, rate;
} endpoint;

static AudioObjectPropertyAddress nominal={kAudioDevicePropertyNominalSampleRate,kAudioObjectPropertyScopeGlobal,0};
static AudioObjectPropertyAddress hogMode={kAudioDevicePropertyHogMode,kAudioObjectPropertyScopeGlobal,0};
static Float64 readRate(AudioDeviceID id){
 Float64 rate=0;
 UInt32 size=sizeof(rate);
 AudioObjectGetPropertyData(id,&nominal,0,NULL,&size,&rate);
 return rate;
}
static void releaseEndpoint(endpoint *e){
 if(e->q){
  if(e->started && atomic_load(&e->queued)==0){
   AudioQueueStop(e->q,false);
   for(int i=0;i<100;i++){
    UInt32 running=0,size=sizeof(running);
    if(AudioQueueGetProperty(e->q,kAudioQueueProperty_IsRunning,&running,&size)||!running)break;
    usleep(2000);
   }
  }
  AudioQueueDispose(e->q,true);
 }
 if(e->original && e->original!=e->rate && readRate(e->id)==e->rate)
  AudioObjectSetPropertyData(e->id,&nominal,0,NULL,sizeof(Float64),&e->original);
 if(e->hog){
  pid_t pid=-1;
  AudioObjectSetPropertyData(e->id,&hogMode,0,NULL,sizeof(pid),&pid);
 }
 free(e);
}
static void completed(void *ctx,AudioQueueRef q,AudioQueueBufferRef b){
 endpoint *e=ctx;
 for(int i=0;i<4;i++)if(e->buffers[i]==b){
  atomic_fetch_sub(&e->queued,b->mAudioDataByteSize/e->stride);
  atomic_store(&e->busy[i],0);
  break;
 }
}
static int configure(endpoint *e,AudioDeviceID id,int rate,int channels,_Bool exclusive){
 e->id=id;e->rate=rate;e->frames=rate/50;e->stride=channels*4;
 if(exclusive){
  pid_t pid=getpid();
  if(AudioObjectSetPropertyData(id,&hogMode,0,NULL,sizeof(pid),&pid))return 1;
  if(pid!=getpid())return 1;
  e->hog=1;
 }
 e->original=readRate(id);
 if(!e->original)return 2;
 if(e->original!=rate){
  if(AudioObjectSetPropertyData(id,&nominal,0,NULL,sizeof(Float64),&e->rate))return 2;
  for(int i=0;i<50 && readRate(id)!=rate;i++)usleep(10000);
  if(readRate(id)!=rate)return 2;
 }
 AudioStreamBasicDescription format={rate,kAudioFormatLinearPCM,kAudioFormatFlagsNativeFloatPacked,e->stride,1,e->stride,channels,32,0};
 if(AudioQueueNewOutput(&format,completed,e,NULL,NULL,0,&e->q))return 3;
 AudioObjectPropertyAddress prop={kAudioDevicePropertyDeviceUID,kAudioObjectPropertyScopeGlobal,0};
 CFStringRef uid=NULL;
 UInt32 size=sizeof(uid);
 if(AudioObjectGetPropertyData(id,&prop,0,NULL,&size,&uid)||!uid)return 3;
 OSStatus status=AudioQueueSetProperty(e->q,kAudioQueueProperty_CurrentDevice,&uid,size);
 CFRelease(uid);
 if(status)return 3;
 for(int i=0;i<4;i++)
  if(AudioQueueAllocateBuffer(e->q,e->frames*e->stride,&e->buffers[i]))return 3;
 return 0;
}
static int capacity(endpoint *e,int *queued){
 *queued=atomic_load(&e->queued);
 for(int i=0;i<4;i++)if(!atomic_load(&e->busy[i]))return e->frames;
 return 0;
}
static int enqueuePCM(endpoint *e,float *samples,int bytes){
 for(int i=0;i<4;i++){
  if(atomic_load(&e->busy[i]))continue;
  AudioQueueBufferRef b=e->buffers[i];
  memcpy(b->mAudioData,samples,bytes);
  b->mAudioDataByteSize=bytes;
  atomic_store(&e->busy[i],1);
  atomic_fetch_add(&e->queued,bytes/e->stride);
  if(AudioQueueEnqueueBuffer(e->q,b,0,NULL))return -1;
  if(!e->started){
   e->started=1;
   return AudioQueueStart(e->q,NULL);
  }
  return 0;
 }
 return -1;
}
*/
import "C"
import (
	"errors"
)

type macSink struct{ e *C.endpoint }

func openSink(rate, channels int, exclusive bool) (pcmSink, error) {
	e := (*C.endpoint)(C.calloc(1, C.sizeof_endpoint))
	code := C.configure(e, C.AudioDeviceID(outputID()), C.int(rate), C.int(channels), C._Bool(exclusive))
	if code != 0 {
		C.releaseEndpoint(e)
		return nil, errors.New([]string{"", "设备不支持独占或已被占用", "设备不支持当前采样率", "无法打开 Core Audio 输出"}[code])
	}
	return macSink{e}, nil
}
func (s macSink) close() { C.releaseEndpoint(s.e) }
func (s macSink) available() (int, int, error) {
	var queued C.int
	free := C.capacity(s.e, &queued)
	return int(free), int(queued), nil
}
func (s macSink) write(buf []float32) error {
	if C.enqueuePCM(s.e, (*C.float)(&buf[0]), C.int(len(buf)*4)) != 0 {
		return errors.New("Core Audio 输出失败")
	}
	return nil
}

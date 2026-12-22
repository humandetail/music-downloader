package main

/*
#cgo LDFLAGS: -lole32 -luuid
#define COBJMACROS
#include <windows.h>
#include <mmdeviceapi.h>
#include <audioclient.h>
#include <stdlib.h>

static const GUID enumeratorClass={0xbcde0395,0xe52f,0x467c,{0x8e,0x3d,0xc4,0x57,0x92,0x91,0x69,0x2e}};
static const GUID enumeratorID={0xa95664d2,0x9614,0x4f35,{0xa7,0x46,0xde,0x8d,0xb6,0x36,0x17,0xe6}};
static const GUID clientID={0x1cb9ad4c,0xdbfa,0x4c32,{0xb1,0x78,0xc2,0xf5,0x68,0xa7,0x03,0xb2}};
static const GUID renderID={0xf294acfc,0x3146,0x4483,{0xa7,0xbf,0xad,0xdc,0xa7,0xc2,0x60,0xe2}};
static IMMDevice *defaultEndpoint(void){
 IMMDeviceEnumerator *list=NULL;
 IMMDevice *device=NULL;
 if(SUCCEEDED(CoCreateInstance(&enumeratorClass,NULL,CLSCTX_ALL,&enumeratorID,(void**)&list))){
  IMMDeviceEnumerator_GetDefaultAudioEndpoint(list,eRender,eConsole,&device);
  IMMDeviceEnumerator_Release(list);
 }
 return device;
}
static void routeName(char *name,int length){
 HRESULT hr=CoInitializeEx(NULL,COINIT_MULTITHREADED);
 if(FAILED(hr)&&hr!=RPC_E_CHANGED_MODE)return;
 IMMDevice *device=defaultEndpoint();
 if(device){
  LPWSTR id=NULL;
  if(SUCCEEDED(IMMDevice_GetId(device,&id))){
   WideCharToMultiByte(CP_UTF8,0,id,-1,name,length,NULL,NULL);
   CoTaskMemFree(id);
  }
  IMMDevice_Release(device);
 }
 if(SUCCEEDED(hr))CoUninitialize();
}

typedef struct{
 IAudioClient *client;
 IAudioRenderClient *render;
 UINT32 frames;
 int com,started,channels,pcm;
} endpoint;
static void releaseEndpoint(endpoint *e){
 if(e->started)IAudioClient_Stop(e->client);
 if(e->render)IAudioRenderClient_Release(e->render);
 if(e->client)IAudioClient_Release(e->client);
 if(e->com)CoUninitialize();
 free(e);
}
static HRESULT configure(endpoint *e,int rate,int channels,_Bool exclusive){
 HRESULT hr=CoInitializeEx(NULL,COINIT_MULTITHREADED);
 if(FAILED(hr))return hr;
 e->com=1;
 IMMDevice *device=defaultEndpoint();
 if(!device)return E_FAIL;
 hr=IMMDevice_Activate(device,&clientID,CLSCTX_ALL,NULL,(void**)&e->client);
 IMMDevice_Release(device);
 if(FAILED(hr))return hr;
 e->channels=channels;
 WAVEFORMATEX format={WAVE_FORMAT_IEEE_FLOAT,channels,rate,rate*channels*4,channels*4,32,0};
 AUDCLNT_SHAREMODE mode=exclusive?AUDCLNT_SHAREMODE_EXCLUSIVE:AUDCLNT_SHAREMODE_SHARED;
 if(exclusive){
  if(IAudioClient_IsFormatSupported(e->client,mode,&format,NULL)!=S_OK){
   format.wFormatTag=WAVE_FORMAT_PCM;
   format.wBitsPerSample=16;
   format.nBlockAlign=channels*2;
   format.nAvgBytesPerSec=rate*channels*2;
   e->pcm=1;
  }
 }else{
  WAVEFORMATEX *mix=NULL;
  hr=IAudioClient_GetMixFormat(e->client,&mix);
  if(FAILED(hr))return hr;
  DWORD mixRate=mix->nSamplesPerSec;
  CoTaskMemFree(mix);
  if(mixRate!=rate)return AUDCLNT_E_UNSUPPORTED_FORMAT;
 }
 hr=IAudioClient_Initialize(e->client,mode,0,800000,0,&format,NULL);
 if(FAILED(hr))return hr;
 hr=IAudioClient_GetBufferSize(e->client,&e->frames);
 if(FAILED(hr))return hr;
 return IAudioClient_GetService(e->client,&renderID,(void**)&e->render);
}
static HRESULT padding(endpoint *e,UINT32 *queued){
 return IAudioClient_GetCurrentPadding(e->client,queued);
}
static HRESULT enqueuePCM(endpoint *e,float *samples,int count){
 UINT32 frames=count/e->channels;
 BYTE *buf=NULL;
 HRESULT hr=IAudioRenderClient_GetBuffer(e->render,frames,&buf);
 if(FAILED(hr))return hr;
 if(e->pcm){
  for(int i=0;i<count;i++){
   float v=samples[i];
   ((short*)buf)[i]=(short)((v>1?1:v< -1?-1:v)*32767);
  }
 }else memcpy(buf,samples,count*4);
 hr=IAudioRenderClient_ReleaseBuffer(e->render,frames,0);
 if(FAILED(hr))return hr;
 if(!e->started){
  hr=IAudioClient_Start(e->client);
  if(SUCCEEDED(hr))e->started=1;
 }
 return hr;
}
*/
import "C"
import "fmt"

func (d *Desktop) Route() string {
	var name [512]C.char
	C.routeName(&name[0], 512)
	return C.GoString(&name[0])
}

type winSink struct{ e *C.endpoint }

func openSink(rate, channels int, exclusive bool) (pcmSink, error) {
	e := (*C.endpoint)(C.calloc(1, C.sizeof_endpoint))
	if hr := C.configure(e, C.int(rate), C.int(channels), C._Bool(exclusive)); hr < 0 {
		C.releaseEndpoint(e)
		return nil, fmt.Errorf("WASAPI 无法打开设备，请检查采样率或占用状态 (0x%X)", uint32(hr))
	}
	return winSink{e}, nil
}
func (s winSink) close() { C.releaseEndpoint(s.e) }
func (s winSink) available() (int, int, error) {
	var queued C.UINT32
	if hr := C.padding(s.e, &queued); hr < 0 {
		return 0, 0, fmt.Errorf("WASAPI 设备异常 (0x%X)", uint32(hr))
	}
	return int(s.e.frames - queued), int(queued), nil
}
func (s winSink) write(buf []float32) error {
	if hr := C.enqueuePCM(s.e, (*C.float)(&buf[0]), C.int(len(buf))); hr < 0 {
		return fmt.Errorf("WASAPI 输出失败 (0x%X)", uint32(hr))
	}
	return nil
}

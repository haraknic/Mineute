//go:build linux && cgo

package main

/*
#include <linux/uinput.h>
#include <fcntl.h>
#include <unistd.h>
#include <stdio.h>
static int buttons[]={BTN_SOUTH,BTN_EAST,BTN_NORTH,BTN_WEST,BTN_TL,BTN_TR,0,0,BTN_SELECT,BTN_START,BTN_THUMBL,BTN_THUMBR};
static int axes[]={ABS_X,ABS_Y,ABS_RX,ABS_RY,ABS_Z,ABS_RZ,ABS_HAT0X,ABS_HAT0Y};
static int createPad(void){
 int f=open("/dev/uinput",O_WRONLY|O_NONBLOCK|O_CLOEXEC);
 if(f<0)return -1;
 if(ioctl(f,UI_SET_EVBIT,EV_KEY)<0||ioctl(f,UI_SET_EVBIT,EV_ABS)<0)goto fail;
 for(int i=0;i<12;i++)if(buttons[i]&&ioctl(f,UI_SET_KEYBIT,buttons[i])<0)goto fail;
 for(int i=0;i<8;i++){
 struct uinput_abs_setup a={0};a.code=axes[i];
 a.absinfo.minimum=i<4?-32767:i<6?0:-1;
 a.absinfo.maximum=i<4?32767:i<6?255:1;
 if(ioctl(f,UI_SET_ABSBIT,axes[i])<0||ioctl(f,UI_ABS_SETUP,&a)<0)goto fail;
 }
 struct uinput_setup setup={0};setup.id.bustype=BUS_USB;setup.id.vendor=0x045e;setup.id.product=0x028e;setup.id.version=1;
 snprintf(setup.name,UINPUT_MAX_NAME_SIZE,"Mineute Gamepad");
 if(ioctl(f,UI_DEV_SETUP,&setup)<0||ioctl(f,UI_DEV_CREATE)<0)goto fail;
 return f;
 fail:close(f);return -1;
}
static void padUpdate(int fd,int b,int x,int y,int rx,int ry,int lt,int rt){
 int axis[]={x,y,rx,ry,lt,rt,((b>>15)&1)-((b>>14)&1),((b>>13)&1)-((b>>12)&1)};
 struct input_event events[21]={0};int n=0;
 for(int i=0;i<12;i++)if(buttons[i])events[n++]=(struct input_event){.type=EV_KEY,.code=buttons[i],.value=(b>>i)&1};
 for(int i=0;i<8;i++)events[n++]=(struct input_event){.type=EV_ABS,.code=axes[i],.value=axis[i]};
 events[n++]=(struct input_event){.type=EV_SYN,.code=SYN_REPORT};
 ssize_t written=write(fd,events,n*sizeof(struct input_event));(void)written;
}
static void destroyPad(int fd){ioctl(fd,UI_DEV_DESTROY);close(fd);}
*/
import "C"
import "errors"

func openPad() (*virtualPad, error) {
	fd := C.createPad()
	if fd < 0 {
		return nil, errors.New("Virtual gamepad requires host access to /dev/uinput. Switch to keyboard mapping to play without it.")
	}
	return &virtualPad{update: func(p padState) {
		C.padUpdate(fd, C.int(p.Buttons), C.int(p.Axes[0]), C.int(p.Axes[1]), C.int(p.Axes[2]), C.int(p.Axes[3]), C.int(p.Triggers[0]), C.int(p.Triggers[1]))
	}, destroy: func() { C.destroyPad(fd) }}, nil
}

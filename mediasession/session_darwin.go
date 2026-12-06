//go:build darwin

package mediasession

/*
#cgo CFLAGS: -x objective-c
#cgo LDFLAGS: -framework Foundation -framework AppKit -framework MediaPlayer
#import <Foundation/Foundation.h>
#import <AppKit/AppKit.h>
#import <MediaPlayer/MediaPlayer.h>
#include <stdlib.h>

extern void icetrayMediaPlay(void);
extern void icetrayMediaPause(void);
extern void icetrayMediaToggle(void);
extern void icetrayMediaStop(void);
extern void icetrayMediaNext(void);
extern void icetrayMediaPrevious(void);

static void icetrayInstallCommands(void) {
	MPRemoteCommandCenter *center = [MPRemoteCommandCenter sharedCommandCenter];
	center.playCommand.enabled = YES;
	center.pauseCommand.enabled = YES;
	center.togglePlayPauseCommand.enabled = YES;
	center.stopCommand.enabled = YES;
	center.nextTrackCommand.enabled = YES;
	center.previousTrackCommand.enabled = YES;
	center.changePlaybackPositionCommand.enabled = NO;
	[center.playCommand addTargetWithHandler:^MPRemoteCommandHandlerStatus(MPRemoteCommandEvent *event) {
		icetrayMediaPlay();
		return MPRemoteCommandHandlerStatusSuccess;
	}];
	[center.pauseCommand addTargetWithHandler:^MPRemoteCommandHandlerStatus(MPRemoteCommandEvent *event) {
		icetrayMediaPause();
		return MPRemoteCommandHandlerStatusSuccess;
	}];
	[center.togglePlayPauseCommand addTargetWithHandler:^MPRemoteCommandHandlerStatus(MPRemoteCommandEvent *event) {
		icetrayMediaToggle();
		return MPRemoteCommandHandlerStatusSuccess;
	}];
	[center.stopCommand addTargetWithHandler:^MPRemoteCommandHandlerStatus(MPRemoteCommandEvent *event) {
		icetrayMediaStop();
		return MPRemoteCommandHandlerStatusSuccess;
	}];
	[center.nextTrackCommand addTargetWithHandler:^MPRemoteCommandHandlerStatus(MPRemoteCommandEvent *event) {
		icetrayMediaNext();
		return MPRemoteCommandHandlerStatusSuccess;
	}];
	[center.previousTrackCommand addTargetWithHandler:^MPRemoteCommandHandlerStatus(MPRemoteCommandEvent *event) {
		icetrayMediaPrevious();
		return MPRemoteCommandHandlerStatusSuccess;
	}];
}

static void icetrayApplyNowPlaying(const char *title, const char *artist, const char *artPath, int status) {
	NSString *titleStr = title ? [NSString stringWithUTF8String:title] : @"";
	NSString *artistStr = artist ? [NSString stringWithUTF8String:artist] : @"";
	NSString *artStr = artPath ? [NSString stringWithUTF8String:artPath] : @"";
	dispatch_async(dispatch_get_main_queue(), ^{
		NSMutableDictionary *info = [NSMutableDictionary dictionary];
		info[MPMediaItemPropertyTitle] = titleStr;
		info[MPMediaItemPropertyArtist] = artistStr;
		info[MPNowPlayingInfoPropertyPlaybackRate] = (status == 1) ? @1.0 : @0.0;
		info[MPNowPlayingInfoPropertyIsLiveStream] = @YES;
		if (artStr.length > 0) {
			NSImage *image = [[NSImage alloc] initWithContentsOfFile:artStr];
			if (image != nil) {
				MPMediaItemArtwork *artwork = [[MPMediaItemArtwork alloc] initWithBoundsSize:image.size requestHandler:^NSImage *(NSSize size) {
					return image;
				}];
				info[MPMediaItemPropertyArtwork] = artwork;
			}
		}
		MPNowPlayingInfoCenter *center = [MPNowPlayingInfoCenter defaultCenter];
		center.nowPlayingInfo = info;
		if (status == 1) {
			center.playbackState = MPNowPlayingPlaybackStatePlaying;
		} else if (status == 2) {
			center.playbackState = MPNowPlayingPlaybackStatePaused;
		} else {
			center.playbackState = MPNowPlayingPlaybackStateStopped;
		}
	});
}

static void icetrayClearNowPlaying(void) {
	dispatch_async(dispatch_get_main_queue(), ^{
		[MPNowPlayingInfoCenter defaultCenter].nowPlayingInfo = nil;
		[MPNowPlayingInfoCenter defaultCenter].playbackState = MPNowPlayingPlaybackStateStopped;
	});
}
*/
import "C"

import (
	"sync"
	"unsafe"
)

var (
	darwinMu    sync.Mutex
	darwinCmds  Commands
	darwinReady bool
)

func Open(cmds Commands) {
	darwinMu.Lock()
	darwinCmds = cmds
	if darwinReady {
		darwinMu.Unlock()
		return
	}
	darwinReady = true
	darwinMu.Unlock()
	C.icetrayInstallCommands()
}

func Update(snap Snapshot) {
	status := C.int(0)
	switch snap.Status {
	case StatusPlaying:
		status = 1
	case StatusPaused:
		status = 2
	}
	title := C.CString(snap.Title)
	artist := C.CString(snap.Artist)
	art := C.CString(snap.ArtPath)
	defer C.free(unsafe.Pointer(title))
	defer C.free(unsafe.Pointer(artist))
	defer C.free(unsafe.Pointer(art))
	C.icetrayApplyNowPlaying(title, artist, art, status)
}

func SetWindowHandle(uintptr) {}

func Close() {
	C.icetrayClearNowPlaying()
}

//export icetrayMediaPlay
func icetrayMediaPlay() {
	withDarwinCmds(func(cmds Commands) { cmds.MediaPlay() })
}

//export icetrayMediaPause
func icetrayMediaPause() {
	withDarwinCmds(func(cmds Commands) { cmds.MediaPause() })
}

//export icetrayMediaToggle
func icetrayMediaToggle() {
	withDarwinCmds(func(cmds Commands) { cmds.MediaPlayPause() })
}

//export icetrayMediaStop
func icetrayMediaStop() {
	withDarwinCmds(func(cmds Commands) { cmds.MediaStop() })
}

//export icetrayMediaNext
func icetrayMediaNext() {
	withDarwinCmds(func(cmds Commands) { cmds.MediaNext() })
}

//export icetrayMediaPrevious
func icetrayMediaPrevious() {
	withDarwinCmds(func(cmds Commands) { cmds.MediaPrevious() })
}

func withDarwinCmds(fn func(Commands)) {
	darwinMu.Lock()
	cmds := darwinCmds
	darwinMu.Unlock()
	if cmds != nil {
		fn(cmds)
	}
}

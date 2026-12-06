//go:build darwin

package startup

/*
#cgo CFLAGS: -x objective-c
#cgo LDFLAGS: -framework Foundation -framework ServiceManagement
#import <Foundation/Foundation.h>
#import <ServiceManagement/ServiceManagement.h>

static int icetrayLoginEnable(void) {
	if (@available(macOS 13.0, *)) {
		NSString *path = [[NSBundle mainBundle] bundlePath];
		if (path == nil || ![path hasSuffix:@".app"]) {
			return 2;
		}
		NSError *error = nil;
		if (![[SMAppService mainAppService] registerAndReturnError:&error]) {
			return 1;
		}
		return 0;
	}
	return 3;
}

static int icetrayLoginDisable(void) {
	if (@available(macOS 13.0, *)) {
		NSError *error = nil;
		if (![[SMAppService mainAppService] unregisterAndReturnError:&error]) {
			return 1;
		}
		return 0;
	}
	return 3;
}

static int icetrayLoginEnabled(void) {
	if (@available(macOS 13.0, *)) {
		return [SMAppService mainAppService].status == SMAppServiceStatusEnabled ? 1 : 0;
	}
	return 0;
}
*/
import "C"
import "errors"

type darwinStartupManager struct{}

func getPlatformStartupManager() StartupManager {
	return darwinStartupManager{}
}

func (darwinStartupManager) Enable() error {
	switch C.icetrayLoginEnable() {
	case 0:
		return nil
	case 2:
		return errors.New("launch on login needs the IceTray application bundle")
	case 3:
		return errors.New("launch on login needs macOS 13 or later")
	default:
		return errors.New("could not enable launch on login")
	}
}

func (darwinStartupManager) Disable() error {
	switch C.icetrayLoginDisable() {
	case 0:
		return nil
	case 3:
		return errors.New("launch on login needs macOS 13 or later")
	default:
		return errors.New("could not disable launch on login")
	}
}

func (darwinStartupManager) IsEnabled() bool {
	return C.icetrayLoginEnabled() == 1
}

// Copyright 2022 The Ebiten Authors
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package gamepad

import (
	"time"

	"github.com/ebitengine/gomobile/app"

	"github.com/hajimehoshi/ebiten/v2/internal/gamepaddb"
)

/*
#include <jni.h>
#include <stdint.h>

// Basically the following code is equivalent to the following Java code:
//
//     InputDevice device = InputDevice.getDevice(deviceID);
//     if (Build.VERSION.SDK_INT >= 31) {
//       VibratorManager manager = device.getVibratorManager();
//       int[] ids = manager.getVibratorIds();
//       if (ids.length >= 2) {
//         // The first motor is the low-frequency (strong) one, and the second one is the
//         // high-frequency (weak) one, as SDL treats them.
//         CombinedVibration.ParallelCombination c = CombinedVibration.startParallel();
//         c.addVibrator(ids[0], VibrationEffect.createOneShot(milliseconds, strong));
//         c.addVibrator(ids[1], VibrationEffect.createOneShot(milliseconds, weak));
//         manager.vibrate(c.combine());
//         return;
//       }
//     }
//     Vibrator v = device.getVibrator();
//     if (Build.VERSION.SDK_INT >= 26) {
//       v.vibrate(VibrationEffect.createOneShot(milliseconds, max(strong, weak)));
//     } else {
//       v.vibrate(milliseconds);
//     }
//
// A motor whose amplitude is 0 is left out, because VibrationEffect rejects a zero amplitude.
// When both are 0, the vibration is cancelled.
//
// Note that this requires a manifest setting:
//
//     <uses-permission android:name="android.permission.VIBRATE"/>
//
#cgo noescape vibrateGamepad
#cgo nocallback vibrateGamepad
static void vibrateGamepad(uintptr_t java_vm, uintptr_t jni_env, uintptr_t ctx, int deviceID, int64_t milliseconds, int strong, int weak) {
  JNIEnv* env = (JNIEnv*)jni_env;

  static int apiLevel = 0;
  if (!apiLevel) {
    const jclass android_os_Build_VERSION = (*env)->FindClass(env, "android/os/Build$VERSION");

    apiLevel = (*env)->GetStaticIntField(
        env, android_os_Build_VERSION,
        (*env)->GetStaticFieldID(env, android_os_Build_VERSION, "SDK_INT", "I"));

    (*env)->DeleteLocalRef(env, android_os_Build_VERSION);
  }

  // InputDevice.getVibrator is available as of API level 16.
  if (apiLevel < 16) {
    return;
  }

  const jclass android_view_InputDevice = (*env)->FindClass(env, "android/view/InputDevice");
  const jobject device =
      (*env)->CallStaticObjectMethod(
          env, android_view_InputDevice,
          (*env)->GetStaticMethodID(env, android_view_InputDevice, "getDevice", "(I)Landroid/view/InputDevice;"),
          deviceID);
  if ((*env)->ExceptionCheck(env) || !device) {
    (*env)->ExceptionClear(env);
    (*env)->DeleteLocalRef(env, android_view_InputDevice);
    return;
  }

  const jclass android_os_VibrationEffect = apiLevel >= 26 ? (*env)->FindClass(env, "android/os/VibrationEffect") : NULL;
  const jmethodID createOneShot = apiLevel >= 26 ?
      (*env)->GetStaticMethodID(env, android_os_VibrationEffect, "createOneShot", "(JI)Landroid/os/VibrationEffect;") : NULL;

  int done = 0;
  if (apiLevel >= 31) {
    const jclass android_os_VibratorManager = (*env)->FindClass(env, "android/os/VibratorManager");
    const jobject manager =
        (*env)->CallObjectMethod(
            env, device,
            (*env)->GetMethodID(env, android_view_InputDevice, "getVibratorManager", "()Landroid/os/VibratorManager;"));
    if ((*env)->ExceptionCheck(env)) {
      (*env)->ExceptionClear(env);
    }
    jintArray ids = NULL;
    if (manager) {
      ids = (jintArray)(*env)->CallObjectMethod(
          env, manager,
          (*env)->GetMethodID(env, android_os_VibratorManager, "getVibratorIds", "()[I"));
    }

    if (!(*env)->ExceptionCheck(env) && ids && (*env)->GetArrayLength(env, ids) >= 2) {
      done = 1;
      if (strong == 0 && weak == 0) {
        (*env)->CallVoidMethod(
            env, manager,
            (*env)->GetMethodID(env, android_os_VibratorManager, "cancel", "()V"));
      } else {
        jint vibratorIDs[2];
        (*env)->GetIntArrayRegion(env, ids, 0, 2, vibratorIDs);
        const jint amplitudes[2] = {strong, weak};

        const jclass android_os_CombinedVibration = (*env)->FindClass(env, "android/os/CombinedVibration");
        const jclass android_os_CombinedVibration_ParallelCombination =
            (*env)->FindClass(env, "android/os/CombinedVibration$ParallelCombination");

        const jobject combination =
            (*env)->CallStaticObjectMethod(
                env, android_os_CombinedVibration,
                (*env)->GetStaticMethodID(env, android_os_CombinedVibration, "startParallel", "()Landroid/os/CombinedVibration$ParallelCombination;"));
        const jmethodID addVibrator =
            (*env)->GetMethodID(env, android_os_CombinedVibration_ParallelCombination, "addVibrator",
                "(ILandroid/os/VibrationEffect;)Landroid/os/CombinedVibration$ParallelCombination;");

        for (int i = 0; i < 2; i++) {
          if (amplitudes[i] == 0) {
            continue;
          }
          const jobject effect =
              (*env)->CallStaticObjectMethod(env, android_os_VibrationEffect, createOneShot, milliseconds, amplitudes[i]);
          if ((*env)->ExceptionCheck(env)) {
            (*env)->ExceptionClear(env);
            continue;
          }
          const jobject result = (*env)->CallObjectMethod(env, combination, addVibrator, vibratorIDs[i], effect);
          (*env)->DeleteLocalRef(env, result);
          (*env)->DeleteLocalRef(env, effect);
        }

        const jobject combined =
            (*env)->CallObjectMethod(
                env, combination,
                (*env)->GetMethodID(env, android_os_CombinedVibration_ParallelCombination, "combine", "()Landroid/os/CombinedVibration;"));
        if (!(*env)->ExceptionCheck(env)) {
          (*env)->CallVoidMethod(
              env, manager,
              (*env)->GetMethodID(env, android_os_VibratorManager, "vibrate", "(Landroid/os/CombinedVibration;)V"),
              combined);
        }

        (*env)->DeleteLocalRef(env, combined);
        (*env)->DeleteLocalRef(env, combination);
        (*env)->DeleteLocalRef(env, android_os_CombinedVibration_ParallelCombination);
        (*env)->DeleteLocalRef(env, android_os_CombinedVibration);
      }
    }
    (*env)->ExceptionClear(env);

    if (ids) {
      (*env)->DeleteLocalRef(env, ids);
    }
    if (manager) {
      (*env)->DeleteLocalRef(env, manager);
    }
    (*env)->DeleteLocalRef(env, android_os_VibratorManager);
  }

  if (!done) {
    const jclass android_os_Vibrator = (*env)->FindClass(env, "android/os/Vibrator");
    const jobject vibrator =
        (*env)->CallObjectMethod(
            env, device,
            (*env)->GetMethodID(env, android_view_InputDevice, "getVibrator", "()Landroid/os/Vibrator;"));
    if ((*env)->ExceptionCheck(env)) {
      (*env)->ExceptionClear(env);
    }
    const jboolean has = vibrator ?
        (*env)->CallBooleanMethod(env, vibrator, (*env)->GetMethodID(env, android_os_Vibrator, "hasVibrator", "()Z")) : JNI_FALSE;

    if (!(*env)->ExceptionCheck(env) && has) {
      const jint amplitude = strong > weak ? strong : weak;
      if (amplitude == 0) {
        (*env)->CallVoidMethod(env, vibrator, (*env)->GetMethodID(env, android_os_Vibrator, "cancel", "()V"));
      } else if (apiLevel >= 26) {
        const jobject effect =
            (*env)->CallStaticObjectMethod(env, android_os_VibrationEffect, createOneShot, milliseconds, amplitude);
        if (!(*env)->ExceptionCheck(env)) {
          (*env)->CallVoidMethod(
              env, vibrator,
              (*env)->GetMethodID(env, android_os_Vibrator, "vibrate", "(Landroid/os/VibrationEffect;)V"),
              effect);
        }
        (*env)->DeleteLocalRef(env, effect);
      } else {
        // Before API level 26, a vibrator has no amplitude.
        (*env)->CallVoidMethod(
            env, vibrator,
            (*env)->GetMethodID(env, android_os_Vibrator, "vibrate", "(J)V"),
            milliseconds);
      }
    }
    (*env)->ExceptionClear(env);

    if (vibrator) {
      (*env)->DeleteLocalRef(env, vibrator);
    }
    (*env)->DeleteLocalRef(env, android_os_Vibrator);
  }

  if (android_os_VibrationEffect) {
    (*env)->DeleteLocalRef(env, android_os_VibrationEffect);
  }
  (*env)->DeleteLocalRef(env, device);
  (*env)->DeleteLocalRef(env, android_view_InputDevice);
}
*/
import "C"

type nativeGamepadsImpl struct{}

func newNativeGamepadsImpl() nativeGamepads {
	return &nativeGamepadsImpl{}
}

func (*nativeGamepadsImpl) init(gamepads *gamepads) error {
	return nil
}

func (*nativeGamepadsImpl) update(gamepads *gamepads) error {
	return nil
}

type nativeGamepadImpl struct {
	androidDeviceID int

	axesReady []bool
	axes      []float64
	buttons   []bool
	hats      []int
}

func (*nativeGamepadImpl) update(gamepad *gamepads) error {
	// Do nothing. The state of gamepads is given via APIs in extern_android.go.
	return nil
}

func (*nativeGamepadImpl) hasOwnStandardLayoutMapping() bool {
	return false
}

func (*nativeGamepadImpl) standardAxisInOwnMapping(axis gamepaddb.StandardAxis) mappingInput {
	return nil
}

func (*nativeGamepadImpl) standardButtonInOwnMapping(button gamepaddb.StandardButton) mappingInput {
	return nil
}

func (g *nativeGamepadImpl) axisCount() int {
	return len(g.axes)
}

func (g *nativeGamepadImpl) buttonCount() int {
	return len(g.buttons)
}

func (g *nativeGamepadImpl) hatCount() int {
	return len(g.hats)
}

func (g *nativeGamepadImpl) isAxisReady(axis int) bool {
	if axis < 0 || axis >= len(g.axesReady) {
		return false
	}
	return g.axesReady[axis]
}

func (g *nativeGamepadImpl) axisValue(axis int) float64 {
	if axis < 0 || axis >= len(g.axes) {
		return 0
	}
	return g.axes[axis]
}

func (g *nativeGamepadImpl) isButtonPressed(button int) bool {
	if button < 0 || button >= len(g.buttons) {
		return false
	}
	return g.buttons[button]
}

func (g *nativeGamepadImpl) buttonValue(button int) float64 {
	if g.isButtonPressed(button) {
		return 1
	}
	return 0
}

func (g *nativeGamepadImpl) hatState(hat int) int {
	if hat < 0 || hat >= len(g.hats) {
		return 0
	}
	return g.hats[hat]
}

func (g *nativeGamepadImpl) vibrate(duration time.Duration, strongMagnitude float64, weakMagnitude float64) {
	milliseconds := int64(duration / time.Millisecond)
	if milliseconds <= 0 {
		return
	}
	deviceID := g.androidDeviceID
	strong := androidAmplitude(strongMagnitude)
	weak := androidAmplitude(weakMagnitude)
	// The call goes through the JVM, which may take a while, so it does not block the caller.
	go func() {
		_ = app.RunOnJVM(func(vm, env, ctx uintptr) error {
			C.vibrateGamepad(C.uintptr_t(vm), C.uintptr_t(env), C.uintptr_t(ctx), C.int(deviceID), C.int64_t(milliseconds), C.int(strong), C.int(weak))
			return nil
		})
	}()
}

func (g *nativeGamepadImpl) isVibrationAvailable() bool {
	// The vibrators of the device are looked up only when it vibrates, through the JVM, so this
	// cannot tell a gamepad without one. IsGamepadVibrationAvailable allows that.
	return true
}

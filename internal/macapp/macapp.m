//go:build darwin && cgo

#import <Cocoa/Cocoa.h>
#import <UserNotifications/UserNotifications.h>
#include "_cgo_export.h"

// Modes: 0 = launched by a click (wait for the response), 1 = deliver a notification,
// 2 = report the permission, 3 = ask for permission.
@interface ABDelegate : NSObject <NSApplicationDelegate, UNUserNotificationCenterDelegate>
@property int mode;
@property (copy) NSString *sound;
@property double timeout;
@property (copy) NSString *ident, *title, *body, *click;
@end

static void abLog(NSString *s) { goLog((char *)[s UTF8String]); }

// Stops the run loop so that control returns to Go; terminate: would exit the process.
static void abStop(void) {
  dispatch_async(dispatch_get_main_queue(), ^{
    [NSApp stop:nil];
    NSEvent *wake = [NSEvent otherEventWithType:NSEventTypeApplicationDefined location:NSZeroPoint
                                  modifierFlags:0 timestamp:0 windowNumber:0 context:nil
                                        subtype:0 data1:0 data2:0];
    [NSApp postEvent:wake atStart:YES];
  });
}

@implementation ABDelegate
- (void)quit { abStop(); }

- (void)applicationWillFinishLaunching:(NSNotification *)n {
  // A click's response is only delivered when the delegate is set before launch completes.
  [UNUserNotificationCenter currentNotificationCenter].delegate = self;
}

- (void)applicationDidFinishLaunching:(NSNotification *)n {
  dispatch_after(dispatch_time(DISPATCH_TIME_NOW, (int64_t)(self.timeout * NSEC_PER_SEC)), dispatch_get_main_queue(), ^{
    abLog(@"timeout");
    abStop();
  });
  UNUserNotificationCenter *center = [UNUserNotificationCenter currentNotificationCenter];
  if (self.mode == 0) return;
  if (self.mode == 2) {
    [center getNotificationSettingsWithCompletionHandler:^(UNNotificationSettings *s) {
      goStatus((int)s.authorizationStatus);
      [self quit];
    }];
    return;
  }
  UNAuthorizationOptions opts = UNAuthorizationOptionAlert | UNAuthorizationOptionSound;
  [center requestAuthorizationWithOptions:opts completionHandler:^(BOOL granted, NSError *error) {
    if (self.mode == 3) {
      goStatus(granted ? 2 : 1);
      [self quit];
      return;
    }
    if (!granted) {
      goFailed((char *)"notifications are not allowed for Agent Notifier");
      [self quit];
      return;
    }
    UNMutableNotificationContent *content = [UNMutableNotificationContent new];
    content.title = self.title;
    content.body = self.body;
    content.threadIdentifier = self.ident;
    if ([self.sound isEqualToString:@"default"]) {
      content.sound = [UNNotificationSound defaultSound];
    } else if (self.sound.length > 0) {
      content.sound = [UNNotificationSound soundNamed:self.sound];
    }
    content.userInfo = @{ @"click" : self.click ?: @"" };
    UNNotificationRequest *request = [UNNotificationRequest requestWithIdentifier:self.ident content:content trigger:nil];
    [center addNotificationRequest:request withCompletionHandler:^(NSError *err) {
      if (err) goFailed((char *)[[err localizedDescription] UTF8String]);
      [self quit];
    }];
  }];
}

- (void)userNotificationCenter:(UNUserNotificationCenter *)c
    didReceiveNotificationResponse:(UNNotificationResponse *)response
             withCompletionHandler:(void (^)(void))done {
  NSString *token = response.notification.request.content.userInfo[@"click"];
  if ([response.actionIdentifier isEqualToString:UNNotificationDefaultActionIdentifier] && token.length > 0) {
    goClick((char *)[token UTF8String]);
  }
  done();
  [self quit];
}

- (void)userNotificationCenter:(UNUserNotificationCenter *)c
       willPresentNotification:(UNNotification *)n
         withCompletionHandler:(void (^)(UNNotificationPresentationOptions))done {
  done(UNNotificationPresentationOptionBanner | UNNotificationPresentationOptionList | UNNotificationPresentationOptionSound);
}
@end

void abRun(int mode, const char *ident, const char *title, const char *body, const char *click, const char *sound, double timeout) {
  @autoreleasepool {
    NSApplication *app = [NSApplication sharedApplication];
    [app setActivationPolicy:NSApplicationActivationPolicyAccessory];
    ABDelegate *d = [ABDelegate new];
    d.mode = mode;
    d.sound = [NSString stringWithUTF8String:sound];
    d.timeout = timeout;
    d.ident = [NSString stringWithUTF8String:ident];
    d.title = [NSString stringWithUTF8String:title];
    d.body = [NSString stringWithUTF8String:body];
    d.click = [NSString stringWithUTF8String:click];
    app.delegate = d;
    [app run];
  }
}

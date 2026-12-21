#import <Cocoa/Cocoa.h>
#import <UserNotifications/UserNotifications.h>

#include "_cgo_export.h"

// The old API is deprecated, but it is the only one that macOS gives to an
// application with an ad hoc signature. It asks the user for permission itself.

@interface GRDNotifier : NSObject <UNUserNotificationCenterDelegate, NSUserNotificationCenterDelegate>
@end

@implementation GRDNotifier
- (void)userNotificationCenter:(UNUserNotificationCenter *)center
    didReceiveNotificationResponse:(UNNotificationResponse *)response
             withCompletionHandler:(void (^)(void))done {
    grdNotificationClicked();
    done();
}

- (void)userNotificationCenter:(NSUserNotificationCenter *)center didActivateNotification:(NSUserNotification *)n {
    [center removeDeliveredNotification:n];
    grdNotificationClicked();
}
@end

static void sendOld(GRDNotifier *notifier, NSString *title, NSString *text) {
    NSUserNotificationCenter *center = [NSUserNotificationCenter defaultUserNotificationCenter];
    center.delegate = notifier;
    NSUserNotification *n = [[NSUserNotification alloc] init];
    n.title = title;
    n.informativeText = text;
    [center deliverNotification:n];
}

bool grdSendNotification(char *cTitle, char *cText) {
    if ([[NSBundle mainBundle] bundleIdentifier] == nil) {
        return false;
    }
    static GRDNotifier *notifier;
    static dispatch_once_t once;
    dispatch_once(&once, ^{ notifier = [[GRDNotifier alloc] init]; });
    @autoreleasepool {
        NSString *title = [NSString stringWithUTF8String:cTitle];
        NSString *text = [NSString stringWithUTF8String:cText];
        UNUserNotificationCenter *center = [UNUserNotificationCenter currentNotificationCenter];
        center.delegate = notifier;
        [center requestAuthorizationWithOptions:UNAuthorizationOptionAlert
                              completionHandler:^(BOOL granted, NSError *error) {
            if (granted) {
                UNMutableNotificationContent *content = [[UNMutableNotificationContent alloc] init];
                content.title = title;
                content.body = text;
                [center addNotificationRequest:[UNNotificationRequest requestWithIdentifier:[[NSUUID UUID] UUIDString]
                                                                                    content:content
                                                                                    trigger:nil]
                         withCompletionHandler:nil];
            } else if (error != nil) {
                dispatch_async(dispatch_get_main_queue(), ^{ sendOld(notifier, title, text); });
            }
        }];
    }
    return true;
}

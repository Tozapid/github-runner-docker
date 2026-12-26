#import <Cocoa/Cocoa.h>
#import <objc/runtime.h>

#include "_cgo_export.h"

// macOS counts minimized windows as visible, so look at them here.
static BOOL grdReopen(id self, SEL cmd, NSApplication *app, BOOL hasVisibleWindows) {
    for (NSWindow *w in app.windows) {
        if (w.miniaturized) {
            [w deminiaturize:nil];
            return NO;
        }
        if (w.visible && w.canBecomeMainWindow) return NO;
    }
    grdDockClicked();
    return NO;
}

// The delegate belongs to GLFW, so the method is added to its class.
void grdWatchDock(void) {
    Class c = object_getClass(NSApp.delegate);
    if (c) {
        class_replaceMethod(c, @selector(applicationShouldHandleReopen:hasVisibleWindows:), (IMP)grdReopen, "c@:@c");
    }
}

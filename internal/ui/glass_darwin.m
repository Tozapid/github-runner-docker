#import <Cocoa/Cocoa.h>
#import <objc/runtime.h>

// The OpenGL view covers the title bar, so moving the window needs its own area.
@interface GRDDragView : NSView
@end

@implementation GRDDragView
- (BOOL)acceptsFirstMouse:(NSEvent *)event { return YES; }
- (void)mouseDown:(NSEvent *)event {
    if (event.clickCount == 2) {
        NSString *action = [NSUserDefaults.standardUserDefaults stringForKey:@"AppleActionOnDoubleClick"];
        if ([action isEqualToString:@"Minimize"]) [self.window performMiniaturize:nil];
        else if (![action isEqualToString:@"None"]) [self.window performZoom:nil];
        return;
    }
    [self.window performWindowDragWithEvent:event];
}
@end

static BOOL grdNo(id self, SEL cmd) { return NO; }

// The views are placed behind the OpenGL view of the window. The system draws
// them, so they follow the theme, "Reduce transparency" and the glass settings.
void grdInstallGlass(void *handle, double sidebar, double inset, double radius, double drag) {
    NSWindow *window = (__bridge NSWindow *)handle;
    NSView *content = window.contentView;
    NSView *frame = content.superview;
    static NSString *const marker = @"grd-glass";
    for (NSView *v in frame.subviews) {
        if ([v.identifier isEqualToString:marker]) return;
    }

    // Resizing below makes Fyne draw a frame, which resets the current context.
    NSOpenGLContext *gl = [NSOpenGLContext currentContext];
    NSRect size = window.frame;

    window.titlebarAppearsTransparent = YES;
    window.titleVisibility = NSWindowTitleHidden;
    window.opaque = NO;
    window.backgroundColor = NSColor.clearColor;
    // An empty toolbar gives the window buttons the margins of system apps.
    window.toolbar = [[NSToolbar alloc] initWithIdentifier:marker];
    window.toolbarStyle = NSWindowToolbarStyleUnified;
    window.styleMask |= NSWindowStyleMaskFullSizeContentView;
    // Make GLFW notice that the content is larger now.
    [window setFrame:NSInsetRect(size, 0, 1) display:NO];
    [window setFrame:size display:YES];

    // GLFW creates an opaque OpenGL surface.
    GLint opacity = 0;
    [gl setValues:&opacity forParameter:NSOpenGLContextParameterSurfaceOpacity];
    [gl update];

    NSVisualEffectView *back = [[NSVisualEffectView alloc] initWithFrame:content.frame];
    back.identifier = marker;
    back.autoresizingMask = NSViewWidthSizable | NSViewHeightSizable;
    back.material = NSVisualEffectMaterialSidebar;
    back.blendingMode = NSVisualEffectBlendingModeBehindWindow;
    back.state = NSVisualEffectStateFollowsWindowActiveState;
    [frame addSubview:back positioned:NSWindowBelow relativeTo:content];

    // Liquid Glass, macOS 26 and later. Looked up by name to build with any SDK.
    Class glassClass = NSClassFromString(@"NSGlassEffectView");
    if (glassClass) {
        NSView *glass = [[glassClass alloc] initWithFrame:
            NSMakeRect(inset, inset, sidebar - 2 * inset, back.bounds.size.height - 2 * inset)];
        glass.autoresizingMask = NSViewHeightSizable;
        [glass setValue:@(radius) forKey:@"cornerRadius"];
        [back addSubview:glass];
    }

    // Buttons near the title bar must get clicks, not move the window.
    class_replaceMethod(content.class, @selector(mouseDownCanMoveWindow), (IMP)grdNo, "c@:");
    NSRect top = content.frame;
    top.origin.y += top.size.height - drag;
    top.size.height = drag;
    GRDDragView *strip = [[GRDDragView alloc] initWithFrame:top];
    strip.autoresizingMask = NSViewWidthSizable | NSViewMinYMargin;
    [frame addSubview:strip positioned:NSWindowAbove relativeTo:content];
}

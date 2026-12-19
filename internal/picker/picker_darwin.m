#import <Cocoa/Cocoa.h>

extern void grdFilePicked(char *path);

// The panel of Finder, attached to the window as a sheet.
void grdPickFile(const char *title, const char *directory) {
    NSOpenPanel *panel = [NSOpenPanel openPanel];
    panel.message = @(title);
    panel.canChooseFiles = YES;
    panel.canChooseDirectories = NO;
    panel.allowsMultipleSelection = NO;
    NSString *dir = @(directory);
    if (dir.length > 0) panel.directoryURL = [NSURL fileURLWithPath:dir isDirectory:YES];
    void (^finish)(NSModalResponse) = ^(NSModalResponse response) {
        // fileSystemRepresentation throws for an empty string.
        NSString *path = response == NSModalResponseOK ? panel.URL.path : nil;
        grdFilePicked(path.length > 0 ? (char *)path.fileSystemRepresentation : "");
    };
    NSWindow *window = NSApp.keyWindow;
    if (window) [panel beginSheetModalForWindow:window completionHandler:finish];
    else [panel beginWithCompletionHandler:finish];
}

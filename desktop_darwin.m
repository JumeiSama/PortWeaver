//go:build darwin && cgo

#import <Cocoa/Cocoa.h>
#import <WebKit/WebKit.h>

extern int mppCloseAction(void);
extern void mppQuit(void);

// 原生窗口只承载本机 Web UI；菜单栏常驻入口保证关闭窗口后仍能找回应用和退出。
@interface MPPDelegate : NSObject <NSApplicationDelegate, NSWindowDelegate, WKNavigationDelegate, WKUIDelegate>
@property(strong) NSWindow *window;
@property(strong) WKWebView *web;
@property(strong) NSStatusItem *statusItem;
@property(copy) NSString *homeURL;
@end

@implementation MPPDelegate
- (void)showWindow:(id)sender {
    [self.window makeKeyAndOrderFront:nil];
    [NSApp activateIgnoringOtherApps:YES];
}
- (void)quit:(id)sender { [NSApp terminate:nil]; }
- (void)applicationDidFinishLaunching:(NSNotification *)notification {
    NSMenu *menu = [NSMenu new];
    NSMenuItem *root = [NSMenuItem new];
    [menu addItem:root];
    NSMenu *appMenu = [NSMenu new];
    NSMenuItem *show = [[NSMenuItem alloc] initWithTitle:@"显示 PortWeaver" action:@selector(showWindow:) keyEquivalent:@"0"];
    show.target = self; [appMenu addItem:show];
    [appMenu addItem:[NSMenuItem separatorItem]];
    NSMenuItem *quit = [[NSMenuItem alloc] initWithTitle:@"退出 PortWeaver" action:@selector(quit:) keyEquivalent:@"q"];
    quit.target = self; [appMenu addItem:quit]; root.submenu = appMenu;
    // WebKit 文本输入需要标准编辑菜单，才能使用 Command+C/V/A/Z。
    NSMenuItem *editRoot = [[NSMenuItem alloc] initWithTitle:@"编辑" action:nil keyEquivalent:@""];
    NSMenu *edit = [[NSMenu alloc] initWithTitle:@"编辑"];
    NSArray *titles = @[@"撤销", @"剪切", @"复制", @"粘贴", @"全选"];
    NSArray *actions = @[@"undo:", @"cut:", @"copy:", @"paste:", @"selectAll:"];
    NSArray *keys = @[@"z", @"x", @"c", @"v", @"a"];
    for (NSUInteger i=0; i<titles.count; i++) {
        [edit addItemWithTitle:titles[i] action:NSSelectorFromString(actions[i]) keyEquivalent:keys[i]];
    }
    editRoot.submenu = edit; [menu addItem:editRoot]; NSApp.mainMenu = menu;
    self.statusItem = [[NSStatusBar systemStatusBar] statusItemWithLength:NSVariableStatusItemLength];
    // 使用独立的单色模板图标，AppKit 自动适配菜单栏明暗；缺失资源时仍可识别应用。
    NSString *statusPath = [[NSBundle mainBundle] pathForResource:@"StatusIconTemplate" ofType:@"png"];
    NSImage *statusIcon = statusPath ? [[NSImage alloc] initWithContentsOfFile:statusPath] : nil;
    if (statusIcon) {
        statusIcon.template = YES;
        statusIcon.size = NSMakeSize(18, 18);
        self.statusItem.button.image = statusIcon;
    } else {
        self.statusItem.button.title = @"PW";
    }
    self.statusItem.button.toolTip = @"PortWeaver";
    self.statusItem.menu = [appMenu copy];
    NSRect frame = NSMakeRect(0, 0, 1260, 820);
    self.window = [[NSWindow alloc] initWithContentRect:frame
        styleMask:NSWindowStyleMaskTitled|NSWindowStyleMaskClosable|NSWindowStyleMaskMiniaturizable|NSWindowStyleMaskResizable
        backing:NSBackingStoreBuffered defer:NO];
    self.window.title = @"PortWeaver";
    self.window.minSize = NSMakeSize(760, 560);
    self.window.delegate = self;
    self.window.releasedWhenClosed = NO;
    self.web = [[WKWebView alloc] initWithFrame:frame configuration:[WKWebViewConfiguration new]];
    self.web.navigationDelegate = self; self.web.UIDelegate = self;
    self.web.autoresizingMask = NSViewWidthSizable|NSViewHeightSizable;
    self.window.contentView = self.web;
    [self.web loadRequest:[NSURLRequest requestWithURL:[NSURL URLWithString:self.homeURL]]];
    [self.window center]; [self showWindow:nil];
}
- (BOOL)applicationShouldHandleReopen:(NSApplication *)app hasVisibleWindows:(BOOL)flag { [self showWindow:nil]; return YES; }
- (BOOL)windowShouldClose:(NSWindow *)sender {
    int action = mppCloseAction();
    if (action == 0) {
        NSAlert *alert = [NSAlert new];
        alert.messageText = @"关闭 PortWeaver";
        alert.informativeText = @"保留后台运行可继续使用代理，或退出并停止所有内核。";
        [alert addButtonWithTitle:@"保留后台运行"];
        [alert addButtonWithTitle:@"退出应用"];
        [alert addButtonWithTitle:@"取消"];
        NSModalResponse choice = [alert runModal];
        if (choice == NSAlertThirdButtonReturn) return NO;
        action = choice == NSAlertSecondButtonReturn ? 1 : 2;
    }
    if (action == 1) [NSApp terminate:nil]; else [self.window orderOut:nil];
    return NO;
}
- (NSApplicationTerminateReply)applicationShouldTerminate:(NSApplication *)sender { mppQuit(); return NSTerminateNow; }
- (void)webView:(WKWebView *)webView didFinishNavigation:(WKNavigation *)navigation {
    NSLog(@"[PortWeaver] 本机界面已载入");
}
- (void)webView:(WKWebView *)webView didFailProvisionalNavigation:(WKNavigation *)navigation withError:(NSError *)error {
    // 明确展示本机界面加载失败，避免用户只能看到空白窗口而无法判断原因。
    NSLog(@"[PortWeaver] 界面加载失败: %@", error.localizedDescription);
    NSAlert *alert = [NSAlert new];
    alert.messageText = @"无法加载 PortWeaver 界面";
    alert.informativeText = error.localizedDescription;
    [alert addButtonWithTitle:@"确定"]; [alert runModal];
}
// UI 中的链接仅允许留在本应用服务；第三方地址交给系统浏览器。
- (void)webView:(WKWebView *)webView decidePolicyForNavigationAction:(WKNavigationAction *)action decisionHandler:(void (^)(WKNavigationActionPolicy))handler {
    NSURL *url = action.request.URL;
    NSURL *home = [NSURL URLWithString:self.homeURL];
    BOOL local = [url.scheme isEqualToString:home.scheme] && [url.host isEqualToString:home.host] && [url.port isEqual:home.port];
    if (!local && [@[@"http", @"https"] containsObject:url.scheme]) [[NSWorkspace sharedWorkspace] openURL:url];
    handler(local ? WKNavigationActionPolicyAllow : WKNavigationActionPolicyCancel);
}
- (void)webView:(WKWebView *)webView runJavaScriptConfirmPanelWithMessage:(NSString *)message initiatedByFrame:(WKFrameInfo *)frame completionHandler:(void (^)(BOOL))handler {
    NSAlert *alert = [NSAlert new]; alert.messageText = message;
    [alert addButtonWithTitle:@"确定"]; [alert addButtonWithTitle:@"取消"];
    handler([alert runModal] == NSAlertFirstButtonReturn);
}
@end

static MPPDelegate *delegate;
void mpp_run(const char *url) {
    @autoreleasepool {
        [NSApplication sharedApplication];
        [NSApp setActivationPolicy:NSApplicationActivationPolicyRegular];
        delegate = [MPPDelegate new]; delegate.homeURL = [NSString stringWithUTF8String:url];
        NSApp.delegate = delegate; [NSApp run];
    }
}
void mpp_open(const char *url) {
    // 不从后台协程直接操作 AppKit；首次启动时由 didFinishLaunching 创建窗口。
    dispatch_async(dispatch_get_main_queue(), ^{ if (delegate.window) [delegate showWindow:nil]; });
}

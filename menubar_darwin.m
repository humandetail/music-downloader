#import <Cocoa/Cocoa.h>
#import <QuartzCore/QuartzCore.h>
extern void syCommand(char *);

// The label never intercepts a click meant for the status button.
@interface SYLyricView : NSView
@end
@implementation SYLyricView
- (NSView *)hitTest:(NSPoint)point { return nil; }
@end

static NSColor *lyricColor(NSString *hex) {
    unsigned value = 0;
    [[NSScanner scannerWithString:[hex substringFromIndex:1]] scanHexInt:&value];
    return [NSColor colorWithSRGBRed:(value >> 16)/255.0 green:((value >> 8)&255)/255.0 blue:(value&255)/255.0 alpha:1];
}

@interface SYSingingLine : NSTextField {
    NSArray *marks, *colors;
    NSMutableArray *edges;
    NSTimer *timer;
    double start, rate, epoch, position;
    CGFloat progress;
}
- (void)sync:(NSDictionary *)paint;
- (void)tick;
@end

@implementation SYSingingLine
- (void)sync:(NSDictionary *)paint {
    [timer invalidate];
    timer = nil;
    [marks release];
    marks = [paint[@"marks"] retain];
    [colors release];
    NSMutableArray *palette = [NSMutableArray new];
    for (NSString *hex in paint[@"colors"]) [palette addObject:lyricColor(hex)];
    colors = palette;
    [edges release];
    edges = [[NSMutableArray alloc] initWithObjects:@0, nil];
    progress = 0;
    self.needsDisplay = YES;
    if (!marks.count) return;
    NSString *text = self.stringValue;
    NSAttributedString *rendered = self.attributedStringValue;
    [text enumerateSubstringsInRange:NSMakeRange(0, text.length) options:NSStringEnumerationByComposedCharacterSequences
      usingBlock:^(NSString *s, NSRange range, NSRange enclosing, BOOL *stop) {
        [edges addObject:@([rendered attributedSubstringFromRange:NSMakeRange(0, NSMaxRange(range))].size.width)];
    }];
    start = [paint[@"at"] doubleValue];
    rate = [paint[@"rate"] doubleValue];
    epoch = [paint[@"clock"] doubleValue];
    if (rate > 0) {
        timer = [NSTimer scheduledTimerWithTimeInterval:1.0/30 target:self selector:@selector(advance:) userInfo:nil repeats:YES];
        timer.tolerance = .005;
    }
    [self tick];
}

- (void)advance:(NSTimer *)sender { [self tick]; }
- (void)tick {
    if (!marks.count) return;
    position = start + (NSDate.date.timeIntervalSince1970*1000 - epoch)*rate;
    NSUInteger i = 0;
    while (i < marks.count && [marks[i] doubleValue] <= position) i++;
    if (i == marks.count) {
        progress = [edges.lastObject doubleValue];
        [timer invalidate];
        timer = nil;
    } else if (i && i < edges.count) {
        double a = [marks[i-1] doubleValue], b = [marks[i] doubleValue];
        CGFloat left = [edges[i-1] doubleValue];
        progress = left + ([edges[i] doubleValue]-left)*(position-a)/(b-a);
    }
    CGFloat width = NSWidth(self.superview.bounds);
    CGFloat offset = MIN(MAX(0,NSWidth(self.frame)-width), MAX(0,progress-width*.55));
    self.frameOrigin = NSMakePoint(-offset, NSMinY(self.frame));
    self.needsDisplay = YES;
}

- (void)drawRect:(NSRect)rect {
    if (!progress) { [super drawRect:rect]; return; }
    CGContextRef ctx = NSGraphicsContext.currentContext.CGContext;
    CGContextBeginTransparencyLayer(ctx, NULL);
    [super drawRect:rect];
    CGContextSaveGState(ctx);
    CGContextClipToRect(ctx, NSMakeRect(0,0,progress+2,NSHeight(self.bounds)));
    CGContextSetBlendMode(ctx, kCGBlendModeSourceAtop);
    if (colors.count == 1) {
        CGContextSetFillColorWithColor(ctx, [colors.firstObject CGColor]);
        CGContextFillRect(ctx, self.bounds);
    } else {
        CGFloat shift = sin(position/800)*NSWidth(self.bounds)*.35;
        NSArray *stops = @[(id)[colors.firstObject CGColor], (id)[colors.lastObject CGColor], (id)[colors.firstObject CGColor]];
        CGGradientRef gradient = CGGradientCreateWithColors(NULL,(CFArrayRef)stops,NULL);
        CGContextDrawLinearGradient(ctx,gradient,CGPointMake(shift,0),CGPointMake(shift+NSWidth(self.bounds),0),
                                    kCGGradientDrawsBeforeStartLocation | kCGGradientDrawsAfterEndLocation);
        CGGradientRelease(gradient);
    }
    CGContextRestoreGState(ctx);
    CGContextEndTransparencyLayer(ctx);
}
- (void)dealloc {
    [marks release];
    [colors release];
    [edges release];
    [super dealloc];
}
@end

@interface SYMenuBar : NSObject {
    NSStatusItem *item;
    NSPopover *panel;
    NSMenu *menu;
    SYLyricView *icon, *clip;
    SYSingingLine *line;
    NSTextField *song, *artist;
    NSView *controls;
    NSButton *play, *panelPlay;
    BOOL hovering, playing;
    BOOL timed;
}
- (void)addItem:(NSString *)name command:(NSString *)command;
- (void)update:(NSString *)title by:(NSString *)by text:(NSString *)text playing:(BOOL)active paint:(NSDictionary *)paint;
@end

static NSImage *symbol(NSString *name, NSString *label, CGFloat size) {
    NSImageSymbolConfiguration *config = [NSImageSymbolConfiguration configurationWithPointSize:size weight:NSFontWeightMedium];
    return [[NSImage imageWithSystemSymbolName:name accessibilityDescription:label] imageWithSymbolConfiguration:config];
}

@implementation SYMenuBar
- (NSButton *)addControls:(NSView *)parent width:(CGFloat)width {
    NSArray *actions = @[@"prev", @"toggle", @"next"];
    NSArray *symbols = @[@"backward.end.fill", @"play.fill", @"forward.end.fill"];
    NSArray *labels = @[@"上一首", @"播放", @"下一首"];
    NSButton *middle = nil;
    for (NSInteger i = 0; i < 3; i++) {
        NSButton *button = [NSButton buttonWithImage:symbol(symbols[i], labels[i], width > 30 ? 16 : 11)
                                             target:self action:@selector(command:)];
        button.bordered = NO;
        button.identifier = actions[i];
        button.toolTip = labels[i];
        button.frame = NSMakeRect(width*i, 0, width, NSHeight(parent.bounds));
        button.autoresizingMask = NSViewHeightSizable;
        button.menu = menu;
        [parent addSubview:button];
        if (i == 1) middle = button;
    }
    return middle;
}

- (instancetype)init {
    self = [super init];
    if (!self) return nil;
    menu = [NSMenu new];
    item = [[[NSStatusBar systemStatusBar] statusItemWithLength:NSSquareStatusItemLength] retain];
    item.autosaveName = @"ShengyuPlayback";
    NSStatusBarButton *button = item.button;
    // Keep the native status button at the menu font's line height.
    button.title = @" ";
    button.font = [NSFont menuBarFontOfSize:13];
    button.target = self;
    button.action = @selector(clicked:);
    [button sendActionOn:NSEventMaskLeftMouseUp | NSEventMaskRightMouseUp];
    NSTrackingAreaOptions opts = NSTrackingMouseEnteredAndExited | NSTrackingActiveAlways | NSTrackingInVisibleRect;
    [button addTrackingArea:[[[NSTrackingArea alloc] initWithRect:NSZeroRect options:opts owner:self userInfo:nil] autorelease]];

    CGFloat h = NSHeight(button.bounds);
    icon = [[[SYLyricView alloc] initWithFrame:NSMakeRect(0, 0, 23, h)] autorelease];
    icon.autoresizingMask = NSViewHeightSizable;
    NSImageView *note = [NSImageView imageViewWithImage:symbol(@"music.note", @"声屿", 13)];
    note.frame = icon.bounds;
    note.autoresizingMask = NSViewWidthSizable | NSViewHeightSizable;
    [icon addSubview:note];
    [button addSubview:icon];
    clip = [[[SYLyricView alloc] initWithFrame:NSMakeRect(23, 0, 160, h)] autorelease];
    clip.wantsLayer = YES;
    clip.layer.masksToBounds = YES;
    clip.autoresizingMask = NSViewHeightSizable;
    [button addSubview:clip];
    line = [[[SYSingingLine alloc] initWithFrame:NSZeroRect] autorelease];
    line.editable = NO;
    line.bordered = NO;
    line.drawsBackground = NO;
    line.lineBreakMode = NSLineBreakByClipping;
    line.font = [NSFont menuBarFontOfSize:13];
    line.autoresizingMask = NSViewMinYMargin | NSViewMaxYMargin;
    line.wantsLayer = YES;
    [clip addSubview:line];
    controls = [[[NSView alloc] initWithFrame:NSMakeRect(116, 0, 72, h)] autorelease];
    controls.autoresizingMask = NSViewHeightSizable;
    controls.hidden = YES;
    [button addSubview:controls];
    play = [self addControls:controls width:24];

    panel = [NSPopover new];
    panel.behavior = NSPopoverBehaviorTransient;
    NSViewController *vc = [[[NSViewController alloc] init] autorelease];
    vc.view = [[[NSView alloc] initWithFrame:NSMakeRect(0, 0, 280, 122)] autorelease];
    song = [NSTextField labelWithString:@"声屿"];
    artist = [NSTextField labelWithString:@""];
    song.font = [NSFont boldSystemFontOfSize:15];
    artist.font = [NSFont systemFontOfSize:12];
    artist.textColor = NSColor.secondaryLabelColor;
    for (NSTextField *label in @[song, artist]) {
        label.frame = NSMakeRect(14, label == song ? 82 : 60, 252, 21);
        label.alignment = NSTextAlignmentCenter;
        label.lineBreakMode = NSLineBreakByTruncatingTail;
        [vc.view addSubview:label];
    }
    NSView *row = [[[NSView alloc] initWithFrame:NSMakeRect(56, 12, 168, 38)] autorelease];
    [vc.view addSubview:row];
    panelPlay = [self addControls:row width:56];
    panel.contentViewController = vc;
    return self;
}

- (void)dealloc {
    [panel close];
    [line sync:nil];
    [panel release];
    [[NSStatusBar systemStatusBar] removeStatusItem:item];
    [item release];
    [menu release];
    [super dealloc];
}

- (void)addItem:(NSString *)name command:(NSString *)command {
    if (!command.length) { [menu addItem:NSMenuItem.separatorItem]; return; }
    NSMenuItem *entry = [menu addItemWithTitle:name action:@selector(command:) keyEquivalent:@""];
    entry.target = self;
    entry.identifier = command;
}

- (void)command:(id)sender {
    NSString *key = [sender identifier];
    syCommand((char *)key.UTF8String);
}

- (void)clicked:(NSButton *)button {
    NSEvent *event = NSApp.currentEvent;
    if (event.type == NSEventTypeRightMouseUp || (event.modifierFlags & NSEventModifierFlagControl)) {
        [panel close];
        [menu popUpMenuPositioningItem:nil atLocation:NSMakePoint(0, NSMinY(button.bounds)) inView:button];
    } else if (panel.shown) {
        [panel close];
    } else {
        [panel showRelativeToRect:button.bounds ofView:button preferredEdge:NSRectEdgeMinY];
    }
}

- (void)layoutLine {
    BOOL hasText = line.stringValue.length > 0;
    controls.hidden = !hovering || !hasText;
    clip.hidden = !hasText;
    clip.frame = NSMakeRect(23, 0, controls.hidden ? 160 : 90, NSHeight(item.button.bounds));
    [line sizeToFit];
    line.frameOrigin = NSMakePoint(0, floor((NSHeight(clip.bounds)-NSHeight(line.frame))/2));
    [line.layer removeAnimationForKey:@"scroll"];
    if (timed) { [line tick]; return; }
    CGFloat overflow = NSWidth(line.frame) - NSWidth(clip.bounds);
    if (!playing || overflow <= 0) return;
    CABasicAnimation *scroll = [CABasicAnimation animationWithKeyPath:@"transform.translation.x"];
    scroll.fromValue = @0;
    scroll.toValue = @(-overflow);
    scroll.beginTime = CACurrentMediaTime() + 0.35;
    scroll.duration = MAX(2, overflow / 34);
    scroll.fillMode = kCAFillModeForwards;
    scroll.removedOnCompletion = NO;
    [line.layer addAnimation:scroll forKey:@"scroll"];
}

- (void)mouseEntered:(NSEvent *)event { hovering = YES; [self layoutLine]; }
- (void)mouseExited:(NSEvent *)event { hovering = NO; [self layoutLine]; }

- (void)update:(NSString *)title by:(NSString *)by text:(NSString *)text playing:(BOOL)active paint:(NSDictionary *)paint {
    playing = active;
    timed = paint != nil;
    song.stringValue = title.length ? title : @"声屿";
    artist.stringValue = by;
    item.button.accessibilityLabel = text.length ? text : song.stringValue;
    item.length = text.length ? 188 : NSSquareStatusItemLength;
    icon.frame = NSMakeRect(0, 0, text.length ? 23 : NSWidth(item.button.bounds), NSHeight(item.button.bounds));
    if (![line.stringValue isEqualToString:text]) {
        CATransition *fade = [CATransition animation];
        fade.duration = .16;
        [line.layer addAnimation:fade forKey:@"fade"];
    }
    line.stringValue = text;
    [line sync:paint];
    for (NSButton *button in @[play, panelPlay]) {
        button.toolTip = active ? @"暂停" : @"播放";
        button.image = symbol(active ? @"pause.fill" : @"play.fill", button.toolTip, button == play ? 11 : 16);
    }
    [self layoutLine];
}
@end

static SYMenuBar *bar;
void syInstall(void) { bar = [SYMenuBar new]; }
void syAddItem(const char *key, const char *name) { [bar addItem:@(name) command:@(key)]; }
void syUpdate(const char *title, const char *by, const char *text, int active, const char *style) {
    NSDictionary *paint = *style ? [NSJSONSerialization JSONObjectWithData:[@(style) dataUsingEncoding:NSUTF8StringEncoding] options:0 error:NULL] : nil;
    [bar update:@(title) by:@(by) text:@(text) playing:active paint:paint];
}
void syDestroy(void) { [bar release]; bar = nil; }

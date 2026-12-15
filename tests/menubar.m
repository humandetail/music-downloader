// clang -framework Cocoa -framework QuartzCore tests/menubar.m -o build/test-menubar && build/test-menubar
#import "../menubar_darwin.m"
#include <assert.h>

static NSString *command;
void syCommand(char *key) { command = @(key); }

int main(void) {
    @autoreleasepool {
        [NSApplication sharedApplication];
        syInstall();
        syAddItem("open", "打开声屿");
        syAddItem("", "");
        syAddItem("quit", "退出声屿");
        assert([[bar valueForKey:@"menu"] numberOfItems] == 3);
        syUpdate("歌曲", "歌手", "这是一行用于检查播放状态和长句歌词滚动的测试文字", 1, "");
        NSStatusItem *item = [bar valueForKey:@"item"];
        NSTextField *line = [bar valueForKey:@"line"];
        NSView *controls = [bar valueForKey:@"controls"];
        NSView *icon = [bar valueForKey:@"icon"];
        NSButton *play = [bar valueForKey:@"play"];
        assert(controls.hidden && [line.layer animationForKey:@"scroll"]);
        assert(NSMaxX(icon.frame) <= NSMinX(line.superview.frame));
        [bar mouseEntered:nil];
        assert(!controls.hidden && [play.toolTip isEqual:@"暂停"]);
        assert(NSMaxX(line.superview.frame) <= NSMinX(controls.frame));
        NSPoint point = [play convertPoint:NSMakePoint(12, 8) toView:item.button.superview];
        assert([item.button hitTest:point] == play);
        [bar command:play];
        assert([command isEqual:@"toggle"]);
        [bar mouseExited:nil];
        syUpdate("歌曲", "歌手", "短句", 0, "");
        assert(![line.layer animationForKey:@"scroll"] && [play.toolTip isEqual:@"播放"]);
        const char *paint = "{\"marks\":[0,500,1000,1500,2000,2500,3000,3500,4000],\"at\":2000,\"clock\":0,\"rate\":0,\"colors\":[\"#ff927c\"]}";
        syUpdate("歌曲", "歌手", "春风吹过蓝色海面", 0, paint);
        CGFloat edge = [[line valueForKey:@"progress"] doubleValue];
        assert(edge > NSWidth(line.frame)*.4 && edge < NSWidth(line.frame)*.6);
        assert(![line valueForKey:@"timer"]);
        [bar mouseEntered:nil];
        assert([[line valueForKey:@"progress"] doubleValue] == edge);
        [bar mouseExited:nil];
        NSString *flow = [NSString stringWithFormat:@"{\"marks\":[0,1000,2000],\"at\":500,\"clock\":%.0f,\"rate\":2,\"colors\":[\"#74dfff\",\"#e494ff\"]}", NSDate.date.timeIntervalSince1970*1000];
        syUpdate("歌曲", "歌手", "春风", 1, flow.UTF8String);
        assert([line valueForKey:@"timer"]);
        NSBitmapImageRep *rep = [line bitmapImageRepForCachingDisplayInRect:line.bounds];
        [line cacheDisplayInRect:line.bounds toBitmapImageRep:rep];
        syUpdate("歌曲", "歌手", "", 0, "");
        assert(![line valueForKey:@"timer"]);
        assert(controls.hidden && line.superview.hidden && !icon.hidden);
        syDestroy();
    }
}

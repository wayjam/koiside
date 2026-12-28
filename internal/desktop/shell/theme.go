package shell

import (
	"bytes"
	"fmt"
	"sync"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"koiside/locales"
)

const sharedCardTransitionDuration = 400 * time.Millisecond

type (
	navIndicatorMatch struct{ scope string }
	heroAppIconMatch  struct{ path string }
	radioDotMatch     struct{ group string }
	sharedCardMatch   struct {
		scope string
		id    string
	}
)

var (
	accentInkColor  = style.LightDark(style.Hex(accentLight), style.Hex(accentDark))
	successInkColor = style.LightDark(style.Hex("#047857"), style.Hex("#6EE7B7"))

	sharedCardAnim = ui.Animation{
		Duration: sharedCardTransitionDuration,
		Ease:     ui.EaseInOut,
		Oklab:    true,
	}
	motionFeedbackAnim = ui.Animation{
		Duration: 140 * time.Millisecond,
		Ease:     ui.EaseOut,
		Oklab:    true,
	}
	motionStatusColorAnim = ui.Animation{
		Duration: 240 * time.Millisecond,
		Oklab:    true,
	}
	motionProgressAnim = ui.Animation{
		Duration:  180 * time.Millisecond,
		Ease:      ui.EaseOut,
		NonMotion: true,
	}

	colorTransition = &ui.Transition{
		Animation: motionFeedbackAnim,
		Colors:    true,
	}
	dropZoneTransition = &ui.Transition{
		Animation: motionFeedbackAnim,
		Colors:    true,
		Shadow:    true,
	}
	heightTransition = &ui.Transition{
		Animation: ui.Snappy,
		Height:    true,
	}
	workspaceEnterAttr = style.Of(
		ui.Animate(&ui.Transition{
			Animation:    ui.Animation{Duration: 180 * time.Millisecond, Ease: ui.EaseOut},
			ExitDuration: 110 * time.Millisecond,
		}),
		style.Enter(style.Opacity(0), style.Y(4)),
	)
	feedbackBannerAttr = style.Of(
		ui.Animate(&ui.Transition{
			Animation:    ui.Animation{Duration: 180 * time.Millisecond, Ease: ui.EaseOut},
			ExitDuration: 110 * time.Millisecond,
		}),
		style.Enter(style.Opacity(0), style.Y(4), style.Scale(0.985)),
		style.Exit(style.Opacity(0)),
	)
	helpStepTransition = ui.Transition{
		Animation:    ui.Animation{Duration: 160 * time.Millisecond, Ease: ui.EaseOut},
		ExitDuration: 90 * time.Millisecond,
	}
	rowInsertAttr = style.Of(
		ui.Animate(&ui.Transition{
			Animation:    ui.Snappy,
			Position:     true,
			Colors:       true,
			ExitDuration: 140 * time.Millisecond,
		}),
		style.Enter(style.Collapse(true), style.Y(6)),
		style.Exit(style.Collapse(true)),
	)
	stepCheckEnterAttr = style.Of(
		ui.Animate(&ui.Transition{Animation: ui.Snappy}),
		style.Enter(style.Scale(0.7), style.Opacity(0)),
	)

	errorShakeFrames = []ui.Keyframe{
		{At: 0, Value: 0},
		{At: 45 * time.Millisecond, Value: 4, Ease: ui.EaseOut},
		{At: 90 * time.Millisecond, Value: -4, Ease: ui.EaseInOut},
		{At: 135 * time.Millisecond, Value: 2, Ease: ui.EaseInOut},
		{At: 180 * time.Millisecond, Value: 0, Ease: ui.EaseOut},
	}
	connectPulseFrames = []ui.Keyframe{
		{At: 0, Value: 0},
		{At: 240 * time.Millisecond, Value: 1, Ease: ui.EaseOut},
	}
	probingBreathFrames = []ui.Keyframe{
		{At: 0, Value: 0.35},
		{At: 600 * time.Millisecond, Value: 1, Ease: ui.EaseInOut},
	}
)

func navIndicatorTransition(scope string) *ui.Transition {
	return &ui.Transition{
		Animation: ui.Snappy,
		Position:  true,
		Size:      true,
		Colors:    true,
		Match:     navIndicatorMatch{scope: scope},
	}
}

func sharedCardTransition(scope, id string) *ui.Transition {
	return &ui.Transition{
		Animation:    sharedCardAnim,
		Position:     true,
		Size:         true,
		Colors:       true,
		Radius:       true,
		Shadow:       true,
		Pose:         true,
		Match:        sharedCardMatch{scope: scope, id: id},
		Fly:          true,
		ScaleContent: true,
	}
}

func heroIconTransition(path string) *ui.Transition {
	return &ui.Transition{
		Animation: sharedCardAnim,
		Position:  true,
		Size:      true,
		Match:     heroAppIconMatch{path: path},
		Fly:       true,
	}
}

func radioDotTransition(group string) *ui.Transition {
	return &ui.Transition{
		Animation: ui.Snappy,
		Position:  true,
		Size:      true,
		Colors:    true,
		Match:     radioDotMatch{group: group},
	}
}

// pressPoseAttr applies a tactile GPU press spring without causing layout shifts.
func pressPoseAttr(pressedScale float32) style.Attr {
	return style.Of(
		style.Pressed(style.Scale(pressedScale)),
		ui.Animate(&ui.Transition{Animation: ui.Snappy, Colors: true, Pose: true}),
	)
}

// applyErrorShakeTrigger plays a horizontal micro-shake each time trigger increments.
func applyErrorShakeTrigger(el ui.Element, trigger *ui.Signal[uint64]) ui.Element {
	kf := ui.NewAnimated(0, ui.Animation{})
	ui.Watch(trigger.Get, func(v, prev uint64) {
		if v > prev && v > 0 {
			kf.Play(errorShakeFrames)
		}
	})
	return el.Style(ui.LivePose(ui.AnimatedPose{X: kf}))
}

// applyErrorShake plays a one-shot micro-shake whenever invalid transitions from false to true.
func applyErrorShake(el ui.Element, invalid func() bool) ui.Element {
	kf := ui.NewAnimated(0, ui.Animation{})
	ui.Watch(invalid, func(bad, prev bool) {
		if bad && !prev {
			kf.Play(errorShakeFrames)
		}
	})
	return el.Style(ui.LivePose(ui.AnimatedPose{X: kf}))
}

// smoothProgress wraps ui.ProgressBar with 180ms eased interpolation for determinate values.
func smoothProgress(key string, valueFn func() float64, labelFn func() string) ui.Element {
	wrap := ui.Box().Key(key)
	smoothed := ui.AnimateTo(func() float32 {
		v := valueFn()
		if v < 0 {
			return 0
		}
		if v > 1 {
			return 1
		}
		return float32(v)
	}, motionProgressAnim)
	wrap.Children(func() {
		ui.Show(func() bool { return valueFn() < 0 }, func() {
			ui.ProgressBar(-1).Style(style.Width(style.Fill)).Label(labelFn)
		}, func() {
			ui.ProgressBar(func() float64 { return float64(smoothed.Get()) }).Style(style.Width(style.Fill)).Label(labelFn)
		})
	})
	return wrap
}

var progressSheen = ui.LinearGradient{Angle: 90, Stops: []ui.GradientStop{
	{Color: style.Transparent, At: 0},
	{Color: style.Hex("#FFFFFF").Alpha(0.22), At: 0.5},
	{Color: style.Transparent, At: 1},
}}

func deliveryProgress(key string, labelFn func() string, valueFn func() float64, completeFn func() bool) ui.Element {
	c := ui.Current()
	wrap := ui.Box().Key(key).Style(style.MinWidth(0), style.Shrink(1))
	fill := ui.AnimateTo(func() float32 {
		if completeFn() {
			return 1
		}
		v := valueFn()
		if v < 0 {
			return 0
		}
		if v > 1 {
			return 1
		}
		return float32(v)
	}, motionProgressAnim)
	completion := ui.AnimateTo(func() float32 {
		if completeFn() {
			return 1
		}
		return 0
	}, motionFeedbackAnim)

	wrap.Children(func() {
		ui.Show(func() bool { return !completeFn() && valueFn() < 0 }, func() {
			ui.ProgressBar(func() float64 {
				if c.Preferences().ReduceMotion {
					return 0
				}
				return -1
			}).Style(style.Width(style.Fill)).Range(0, 1, -1).Label(labelFn).Busy(true)
		}, func() {
			bar := ui.ProgressBar(func() float64 {
				if c.Preferences().ReduceMotion {
					if completeFn() {
						return 1
					}
					v := valueFn()
					if v < 0 {
						return 0
					}
					return min(v, 1)
				}
				return float64(fill.Get())
			}).Style(
				style.Width(style.Fill),
				style.When(completeFn, style.TextColor(successInkColor)),
			).Label(labelFn).Range(0, 1, func() float64 {
				if completeFn() {
					return 1
				}
				return min(valueFn(), 1)
			})
			var lastComplete bool
			lastStill := c.Preferences().ReduceMotion
			lastRTL := c.Direction() == ui.RightToLeft
			ui.Effect(func() {
				_ = fill.Get()
				_ = completion.Get()
				lastComplete = completeFn()
				lastStill = c.Preferences().ReduceMotion
				lastRTL = c.Direction() == ui.RightToLeft
				bar.Repaint()
			})
			bar.DrawOver(func(p *ui.Painter, r ui.Rect) {
				if lastStill {
					return
				}
				curFill := fill.Peek()
				curCompletion := completion.Peek()
				if curFill <= 0 || lastComplete && curCompletion == 1 {
					return
				}
				filled := ui.Rect{X: r.X, Y: r.Y, W: r.W * curFill, H: r.H}
				if lastRTL {
					filled.X += r.W - filled.W
				}
				if lastComplete {
					flash := 0.44 * min(curCompletion, 1-curCompletion)
					p.Fill(filled, style.Hex("#FFFFFF").Alpha(flash), r.H/2)
					return
				}
				p.AnimationFrameRate(30)
				band := min(44, r.W*0.35)
				phase := float32(p.Now().UnixMilli()%2000) / 2000
				if lastRTL {
					phase = 1 - phase
				}
				x := filled.X - band + (filled.W+band)*phase
				p.Clip(filled, r.H/2, func() {
					p.FillGradient(ui.Rect{X: x, Y: r.Y, W: band, H: r.H}, progressSheen, 0)
				})
			})
		})
	})
	return wrap
}

func successInk(t *ui.Theme) style.Color {
	if t.Dark {
		return style.Hex("#6EE7B7")
	}
	return style.Hex("#047857")
}

func rowCaret(size float32) {
	ui.Icon(phCaretRight).Style(
		style.Width(size),
		style.Height(size),
		style.TextColor(style.Palette.TextMuted),
		style.GroupHover(style.X(2)),
		ui.Animate(&ui.Transition{Animation: ui.Snappy, Pose: true}),
	).AccessHidden(true)
}

func statusDot(key string, size float32, targetFn func() style.Color, connectedFn, probingFn func() bool) ui.Element {
	c := ui.Current()
	col := ui.AnimateColorTo(targetFn, motionStatusColorAnim)
	pulse := ui.NewAnimated(1, ui.Animation{})
	ui.Watch(connectedFn, func(conn, prev bool) {
		if conn && !prev {
			pulse.Play(connectPulseFrames)
		}
	})
	breath := ui.NewAnimated(1, ui.Animation{})
	ui.Watch(func() bool {
		return probingFn() && !c.Preferences().ReduceMotion
	}, func(on, _ bool) {
		if on {
			breath.Play(probingBreathFrames, ui.KeyframeOptions{Repeat: ui.RepeatForever, Alternate: true, NonMotion: true})
		} else {
			breath.Stop()
			breath.Jump(1)
		}
	})

	dot := ui.Box().Key(key).Style(
		style.Width(size),
		style.Height(size),
		style.NoShrink(true),
		style.Radius(size/2),
		style.Background(col.Get),
		ui.LiveOpacity(breath),
	).AccessHidden(true)

	var lastTarget style.Color
	ui.Effect(func() {
		_ = pulse.Get()
		lastTarget = targetFn()
		dot.Repaint()
	})
	dot.DrawOver(func(p *ui.Painter, r ui.Rect) {
		phase := pulse.Peek()
		if phase < 1 && lastTarget.IsSet() {
			outset := size * 0.6 * phase
			ring := ui.Rect{X: r.X - outset, Y: r.Y - outset, W: r.W + 2*outset, H: r.H + 2*outset}
			p.Border(ring, lastTarget.Alpha(0.7*(1-phase)), 1, ring.W/2)
		}
	})
	return dot
}

type bitmapKey struct {
	size int
	hash uint64
}

var bitmapCache = struct {
	mu    sync.RWMutex
	items map[bitmapKey]*ui.Bitmap
}{
	items: map[bitmapKey]*ui.Bitmap{},
}

func fnv1a64(data []byte) uint64 {
	const (
		offset64 = 14695981039346656037
		prime64  = 1099511628211
	)
	var h uint64 = offset64
	for _, b := range data {
		h ^= uint64(b)
		h *= prime64
	}
	return h
}

func cachedBitmap(pngData []byte) *ui.Bitmap {
	if len(pngData) == 0 {
		return nil
	}
	key := bitmapKey{size: len(pngData), hash: fnv1a64(pngData)}
	bitmapCache.mu.RLock()
	bm, ok := bitmapCache.items[key]
	bitmapCache.mu.RUnlock()
	if ok {
		return bm
	}

	bm, err := ui.DecodeBitmap(pngData)
	if err != nil {
		return nil
	}
	bitmapCache.mu.Lock()
	if len(bitmapCache.items) > 64 {
		bitmapCache.items = map[bitmapKey]*ui.Bitmap{}
	}
	bitmapCache.items[key] = bm
	bitmapCache.mu.Unlock()
	return bm
}

var (
	shellDarkTheme  = buildShellTheme(true)
	shellLightTheme = buildShellTheme(false)
)

func buildShellTheme(dark bool) *ui.Theme {
	base := ui.LightTheme()
	if dark {
		base = ui.DarkTheme()
		base.Dark = true
		base.Background = style.Hex("#111419")
		base.Surface = style.Hex("#1A1F27")
		base.SurfaceHover = style.Hex("#222833")
		base.SurfacePressed = style.Hex("#2A3240")
		base.Border = style.Hex("#2A313D")
		base.Selection = style.Hex("#1C2F4D")
		base.Text = style.Hex("#F3F4F6")
		base.TextMuted = style.Hex("#94A3B8")
		base.Accent = style.Hex("#2563EB")
		base.AccentHover = style.Hex("#1D4ED8")
		base.AccentPressed = style.Hex("#1E40AF")
		base.AccentText = style.Hex("#FFFFFF")
		base.InactiveAccent = style.Hex("#475569")
		base.Focus = style.Hex("#64A8FF").Alpha(0.65)
		base.Inverse = style.Hex("#F3F4F6")
		base.InverseText = style.Hex("#111419")
		base.Scrollbar = style.RGBA(255, 255, 255, 0.32)
	} else {
		base.Dark = false
		base.Background = style.Hex("#F3F5F8")
		base.Surface = style.Hex("#FFFFFF")
		base.SurfaceHover = style.Hex("#F1F5F9")
		base.SurfacePressed = style.Hex("#E2E8F0")
		base.Border = style.Hex("#E2E8F0")
		base.Selection = style.Hex("#E8F1FD")
		base.Text = style.Hex("#0F172A")
		base.TextMuted = style.Hex("#64748B")
		base.Accent = style.Hex("#1769D2")
		base.AccentHover = style.Hex("#1358B0")
		base.AccentPressed = style.Hex("#0F468D")
		base.AccentText = style.Hex("#FFFFFF")
		base.InactiveAccent = style.Hex("#94A3B8")
		base.Focus = style.Hex("#1769D2").Alpha(0.55)
		base.Inverse = style.Hex("#0F172A")
		base.InverseText = style.Hex("#FFFFFF")
		base.Scrollbar = style.RGBA(15, 23, 42, 0.28)
	}
	return base
}

// accentInk returns the readable blue accent for text and icons over Background, Surface, or Selection.
func accentInk(t *ui.Theme) style.Color {
	if t.Dark {
		return style.Hex(accentDark)
	}
	return style.Hex(accentLight)
}

// Typography tokens following optical hierarchy, size-adapted line height & tracking,
// balanced headings, orphan-resistant body text, and tabular numerals.
var (
	typoRoot = style.Of(
		style.LineHeight(1.52),
	)
	typoHeroTitle = style.Of(
		style.FontSize(28),
		style.FontWeight(style.Bold),
		style.LineHeight(1.18),
		style.LetterSpacing(-0.7),
		style.Balance(true),
	)
	typoPageTitle = style.Of(
		style.FontSize(26),
		style.FontWeight(style.Bold),
		style.LineHeight(1.22),
		style.LetterSpacing(-0.6),
		style.Balance(true),
	)
	typoPageSubtitle = style.Of(
		style.FontSize(13),
		style.FontWeight(style.Regular),
		style.LineHeight(1.55),
		style.TextColor(style.Palette.TextMuted),
		style.Pretty(true),
		style.MaxWidth(style.Px(640)),
	)
	typoCardTitle = style.Of(
		style.FontSize(18),
		style.FontWeight(style.Semibold),
		style.LineHeight(1.28),
		style.LetterSpacing(-0.3),
		style.Balance(true),
	)
	typoModalTitle = style.Of(
		style.FontSize(16),
		style.FontWeight(style.Semibold),
		style.LineHeight(1.32),
		style.LetterSpacing(-0.2),
		style.Balance(true),
	)
	typoSectionHeading = style.Of(
		style.FontSize(13),
		style.FontWeight(style.Semibold),
		style.LineHeight(1.35),
		style.LetterSpacing(0.2),
		style.TextColor(style.Palette.TextMuted),
	)
	typoRowTitle = style.Of(
		style.FontSize(14),
		style.FontWeight(style.Semibold),
		style.LineHeight(1.38),
		style.LetterSpacing(-0.1),
	)
	typoRowTitleCompact = style.Of(
		style.FontSize(13),
		style.FontWeight(style.Semibold),
		style.LineHeight(1.38),
	)
	typoBody = style.Of(
		style.FontSize(13),
		style.FontWeight(style.Regular),
		style.LineHeight(1.60),
		style.Pretty(true),
		style.MaxWidth(style.Px(640)),
	)
	typoCaption = style.Of(
		style.FontSize(12),
		style.FontWeight(style.Regular),
		style.LineHeight(1.55),
		style.TextColor(style.Palette.TextMuted),
		style.Pretty(true),
		style.MaxWidth(style.Px(640)),
	)
	typoHint = style.Of(
		style.FontSize(11),
		style.FontWeight(style.Regular),
		style.LineHeight(1.50),
		style.TextColor(style.Palette.TextMuted),
		style.Pretty(true),
	)
	typoBadge = style.Of(
		style.FontSize(11),
		style.FontWeight(style.Semibold),
		style.LineHeight(1.25),
		style.LetterSpacing(0.25),
		style.FontFeatures("tnum"),
		style.SingleLine(true),
	)
	typoNumeric = style.Of(
		style.FontFeatures("tnum"),
	)
)

// sectionGroup pairs a section heading closely with its content (proximity: tight inside, roomy outside).
func sectionGroup(heading string, trailing func(), content func()) {
	ui.Column().Style(style.Width(style.Fill), style.Margin(6, 0, 0, 0), style.Gap(7)).Children(func() {
		if trailing != nil {
			ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(8)).Children(func() {
				ui.Text(heading).Style(typoSectionHeading, style.Grow(1))
				trailing()
			})
		} else {
			ui.Text(heading).Style(typoSectionHeading)
		}
		if content != nil {
			content()
		}
	})
}

func monoText[V ui.StringValue](s V) ui.Element {
	return ui.Text(s).Style(style.Font("monospace"), style.FontSize(11.5), style.LineHeight(1.45), style.FontFeatures("tnum"))
}

func uiBtn[V ui.StringValue](key string, label V) ui.Element {
	return ui.Button(label).Key(key).Style(
		style.Cursor(style.CursorPointer),
		pressPoseAttr(0.985),
	)
}

func uiPrimaryBtn[V ui.StringValue](key string, label V) ui.Element {
	return ui.PrimaryButton(label).Key(key).Style(
		style.Cursor(style.CursorPointer),
		pressPoseAttr(0.985),
	)
}

// uiBtnWithTip creates a button with an optional hover tooltip when disabled or active.
func uiBtnWithTip[V ui.StringValue, B ui.BoolValue, T ui.StringValue](key string, label V, disabled B, tip T) ui.Element {
	wrap := ui.Row().Key(key + "-tip-wrap").Tooltip(tip)
	var btn ui.Element
	wrap.Children(func() {
		btn = uiBtn(key, label).Disabled(disabled)
	})
	return btn
}

// uiPrimaryBtnWithTip creates a primary button with an optional hover tooltip when disabled or active.
func uiPrimaryBtnWithTip[V ui.StringValue, B ui.BoolValue, T ui.StringValue](key string, label V, disabled B, tip T) ui.Element {
	wrap := ui.Row().Key(key + "-tip-wrap").Tooltip(tip)
	var btn ui.Element
	wrap.Children(func() {
		btn = uiPrimaryBtn(key, label).Disabled(disabled)
	})
	return btn
}

func readStringValue(v any) string {
	switch s := v.(type) {
	case string:
		return s
	case func() string:
		return s()
	case *ui.Signal[string]:
		return s.Get()
	case *ui.Memo[string]:
		return s.Get()
	default:
		return ""
	}
}

func readBoolValue(v any) bool {
	switch b := v.(type) {
	case bool:
		return b
	case func() bool:
		return b()
	case *ui.Signal[bool]:
		return b.Get()
	case *ui.Memo[bool]:
		return b.Get()
	default:
		return false
	}
}

// deviceBtn creates a button that requires a connected device. When disconnected,
// it is disabled and displays a hover tooltip instructing the user to connect and trust iPhone via USB.
func (m *Model) deviceBtn(msg locales.Messages, key string, label any, primary bool, extraDisabled any) ui.Element {
	labelFn := func() string { return readStringValue(label) }
	disabled := func() bool {
		if !m.hasConnectedDevice() {
			return true
		}
		return readBoolValue(extraDisabled)
	}
	tip := func() string {
		if !m.hasConnectedDevice() {
			return msg.ToolInstallNeedDevice()
		}
		return ""
	}
	if primary {
		return uiPrimaryBtnWithTip(key, labelFn, disabled, tip)
	}
	return uiBtnWithTip(key, labelFn, disabled, tip)
}

var (
	surfaceCardLight = style.Of(
		style.Width(style.Fill),
		style.Radius(14),
		style.Background(style.Palette.Surface),
		style.BorderWidth(1),
		style.BorderColor(style.Palette.Border.Alpha(0.85)),
		style.Shadow(style.BoxShadow{X: 0, Y: 1, Blur: 4, Spread: 0, Color: style.RGBA(15, 23, 42, 0.05)}),
	)
	surfaceCardDark = style.Of(
		style.Width(style.Fill),
		style.Radius(14),
		style.Background(style.Palette.Surface),
		style.BorderWidth(1),
		style.BorderColor(style.Palette.Border),
		style.Shadow(style.BoxShadow{X: 0, Y: 1, Blur: 0, Spread: 0, Color: style.RGBA(255, 255, 255, 0.06), Inset: true}),
	)
	insetGroupLight = style.Of(
		style.Width(style.Fill),
		style.Radius(12),
		style.Background(style.Palette.Surface),
		style.Overflow(style.Clip),
		style.BorderWidth(1),
		style.BorderColor(style.Palette.Border),
	)
	insetGroupDark = style.Of(
		style.Width(style.Fill),
		style.Radius(12),
		style.Background(style.Palette.Surface),
		style.Overflow(style.Clip),
		style.BorderWidth(1),
		style.BorderColor(style.Palette.Border),
		style.Shadow(style.BoxShadow{X: 0, Y: 1, Blur: 0, Spread: 0, Color: style.RGBA(255, 255, 255, 0.05), Inset: true}),
	)
)

// surfaceCard styles a primary focus card using calibrated elevation (single border or subtle top bevel, no heavy ghost shadow).
func surfaceCard(key string) ui.Element {
	c := ui.Current()
	return ui.Column().Key(key).Style(style.Dynamic(func() style.Attr {
		if c.Theme().Dark {
			return surfaceCardDark
		}
		return surfaceCardLight
	}))
}

// insetGroup creates an Inset Grouped container with rounded corners and internal dividers.
func insetGroup(key string, fn func()) {
	c := ui.Current()
	ui.Column().Key(key).Style(style.Dynamic(func() style.Attr {
		if c.Theme().Dark {
			return insetGroupDark
		}
		return insetGroupLight
	})).Children(fn)
}

// groupRow renders an interactive list row inside an insetGroup with pointer cursor, smooth color transition, and chevron shift.
func groupRow(key, label string, onContent func(), trailing func()) ui.Element {
	row := ui.ButtonBase().Key(key).Group().Style(
		style.Width(style.Fill),
		style.Padding(12, 16),
		style.Background(style.Palette.Surface),
		style.Hover(style.Background(style.Palette.SurfaceHover)),
		style.Pressed(style.Background(style.Palette.SurfacePressed)),
		style.Cursor(style.CursorPointer),
		pressPoseAttr(0.992),
	).Label(label)
	row.Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Gap(12), style.Align(style.Center)).Children(func() {
			if onContent != nil {
				onContent()
			}
			if trailing != nil {
				trailing()
			} else {
				rowCaret(15)
			}
		})
	})
	return row
}

// primaryActionButton renders the hero Oklab gradient action button with pointer cursor, subtle tactile bevel, and press spring.
func primaryActionButton(key, label string, icon *ui.SVG) ui.Element {
	c := ui.Current()
	btn := ui.ButtonBase().Key(key).Style(
		style.Width(style.Fill),
		style.Height(46),
		style.Radius(12),
		style.Cursor(style.CursorPointer),
		style.Dynamic(func() style.Attr {
			from := style.Hex("#1F73DC")
			to := style.Hex("#1769D2")
			if c.Theme().Dark {
				from = style.Hex("#2563EB")
				to = style.Hex("#1D4ED8")
			}
			return ui.GradientFill(ui.LinearGradient{
				From:  from,
				To:    to,
				Angle: 90,
				Oklab: true,
			})
		}),
		style.Shadow(style.BoxShadow{X: 0, Y: 1, Blur: 0, Spread: 0, Color: style.RGBA(255, 255, 255, 0.22), Inset: true}),
		style.Align(style.Center),
		style.Justify(style.Center),
		pressPoseAttr(0.988),
	).Label(label)

	btn.Children(func() {
		ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
			if icon != nil {
				ui.Icon(icon).Style(style.Width(17), style.Height(17), style.TextColor(style.Hex("#FFFFFF")))
			}
			ui.Text(label).Style(style.FontWeight(style.Bold), style.FontSize(14), style.TextColor(style.Hex("#FFFFFF")), style.SingleLine(true))
		})
	})
	return btn
}

// appIconBadge renders the extracted AppIcon PNG if available, otherwise falls back to a crisp Phosphor badge.
func appIconBadge(file archiveState, size float32) {
	appIconBadgeWithMatch(file, size, "")
}

// appIconBadgeHero renders the app icon as a shared-element Fly hero across screens.
func appIconBadgeHero(file archiveState, size float32) {
	appIconBadgeWithMatch(file, size, file.path)
}

func appIconBadgeWithMatch(file archiveState, size float32, matchPath string) {
	var el ui.Element
	if bm := cachedBitmap(file.report.IconPNG); bm != nil {
		el = ui.Image(bm).Fit(ui.Cover).Style(style.Width(size), style.Height(size), style.Radius(size*0.22), style.BorderWidth(1), style.BorderColor(style.RGBA(0, 0, 0, 0.08)))
	} else {
		glyph := phCubeFill
		bg := style.Hex("#1769D2")
		if file.err != "" {
			glyph = phWarningFill
			bg = style.Hex("#DC2626")
		} else if hasBlockedFairPlay(file.report) {
			glyph = phLockKeyDuotone
			bg = style.Hex("#D97706")
		} else if bytes.Contains(bytes.ToLower([]byte(file.path)), []byte("stream")) {
			glyph = phPaperPlaneTiltDuotone
			bg = style.Hex("#0284C7")
		}
		el = ui.Row().Style(style.Width(size), style.Height(size), style.Radius(size*0.24), style.Background(bg), style.Shadow(style.BoxShadow{X: 0, Y: 1, Blur: 0, Spread: 0, Color: style.RGBA(255, 255, 255, 0.2), Inset: true}), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
			if glyph == phLockKeyDuotone || glyph == phPaperPlaneTiltDuotone {
				ui.Image(glyph).Style(style.Width(size*0.56), style.Height(size*0.56), style.TextColor(style.Hex("#FFFFFF")))
			} else {
				ui.Icon(glyph).Style(style.Width(size*0.54), style.Height(size*0.54), style.TextColor(style.Hex("#FFFFFF")))
			}
		})
	}
	if matchPath != "" {
		el.Key("hero-icon-" + matchPath).Style(ui.Animate(heroIconTransition(matchPath)))
	}
}

var (
	ambientGlowLight = ui.GradientFill(ui.RadialGradient{
		Center: ui.Point{X: 0.8, Y: 0.15},
		Radius: 240,
		Oklab:  true,
		Stops: []ui.GradientStop{
			{Color: style.Hex("#3B82F6").Alpha(0.11), At: 0},
			{Color: style.Hex("#3B82F6").Alpha(0), At: 1},
		},
	})
	ambientGlowDark = ui.GradientFill(ui.RadialGradient{
		Center: ui.Point{X: 0.8, Y: 0.15},
		Radius: 240,
		Oklab:  true,
		Stops: []ui.GradientStop{
			{Color: style.Hex("#60A5FA").Alpha(0.10), At: 0},
			{Color: style.Hex("#111419").Alpha(0), At: 1},
		},
	})
	sidebarGlowLight = ui.GradientFill(ui.RadialGradient{
		Center: ui.Point{X: 0.25, Y: 0.3},
		Radius: 150,
		Oklab:  true,
		Stops: []ui.GradientStop{
			{Color: style.Hex("#3B82F6").Alpha(0.08), At: 0},
			{Color: style.Hex("#3B82F6").Alpha(0), At: 1},
		},
	})
	sidebarGlowDark = ui.GradientFill(ui.RadialGradient{
		Center: ui.Point{X: 0.25, Y: 0.3},
		Radius: 150,
		Oklab:  true,
		Stops: []ui.GradientStop{
			{Color: style.Hex("#60A5FA").Alpha(0.07), At: 0},
			{Color: style.Hex("#111419").Alpha(0), At: 1},
		},
	})
)

func ambientGlow() {
	c := ui.Current()
	ui.Box().Style(
		style.Position(style.Absolute),
		style.Top(-40),
		style.Right(-40),
		style.Width(360),
		style.Height(240),
		style.Dynamic(func() style.Attr {
			if c.Theme().Dark {
				return ambientGlowDark
			}
			return ambientGlowLight
		}),
	).PassThrough(true)
}

// brandLogoBadge renders the KoiSide brand mark inside a crafted macOS app icon tile.
// The pure background, crisp border, and soft elevation ensure the vibrant koi colors
// stay sharp and harmonious across light, dark, and translucent vibrancy backgrounds.
func brandLogoBadge(size float32) ui.Element {
	radius := size * 0.25
	iconSize := size * 0.75
	bg := style.LightDark(style.Hex("#FFFFFF"), style.Hex("#1E2530"))
	border := style.LightDark(style.Palette.Border.Alpha(0.75), style.Hex("#2A3342"))
	shadowCol := style.LightDark(style.RGBA(15, 23, 42, 0.08), style.RGBA(0, 0, 0, 0.40))
	blur := size * 0.12
	yOffset := size * 0.05
	badge := ui.Row().
		Style(
			style.Width(size),
			style.Height(size),
			style.Radius(radius),
			style.Background(bg),
			style.BorderWidth(1),
			style.BorderColor(border),
			style.Shadow(style.BoxShadow{X: 0, Y: yOffset, Blur: blur, Spread: 0, Color: shadowCol}),
			style.Align(style.Center),
			style.Justify(style.Center),
		)
	badge.Children(func() {
		ui.Image(brandLogo).Fit(ui.Contain).Style(style.Width(iconSize), style.Height(iconSize))
	})
	return badge
}

func sidebarLogoGlow() {
	c := ui.Current()
	ui.Box().Key("sidebar-logo-glow").Style(
		style.Position(style.Absolute),
		style.Top(-20),
		style.Left(-20),
		style.Width(240),
		style.Height(140),
		style.Dynamic(func() style.Attr {
			if c.Theme().Dark {
				return sidebarGlowDark
			}
			return sidebarGlowLight
		}),
	).PassThrough(true)
}

func stepIndicatorBar(activeFn func() int, steps []string, onSelect func(int)) {
	ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Gap(8), style.Align(style.Center)).Children(func() {
		for i, label := range steps {
			stepNum := i + 1
			isActive := func() bool { return activeFn() == stepNum }
			isDone := func() bool { return stepNum < activeFn() }
			pill := ui.ButtonBase().Key(label).Style(
				style.Padding(5, 11),
				style.Radius(8),
				style.BorderWidth(1),
				style.Dynamic(func() style.Attr {
					if isActive() {
						return style.Of(style.Background(style.Palette.Accent), style.BorderColor(style.Palette.Accent))
					}
					if isDone() {
						return style.Of(style.Background(style.Palette.Selection), style.BorderColor(accentInkColor.Alpha(0.35)))
					}
					return style.Of(style.Background(style.Palette.Surface), style.BorderColor(style.Palette.Border))
				}),
				ui.Animate(colorTransition),
			).Label(label)
			if onSelect != nil {
				pill.Style(style.Cursor(style.CursorPointer), pressPoseAttr(0.975))
				pill.OnClick(func() {
					onSelect(stepNum)
				})
			}
			pill.Children(func() {
				ui.Row().Style(style.Gap(5), style.Align(style.Center)).Children(func() {
					ui.Show(isDone, func() {
						ui.Icon(phCheckCircleFill).Key("step-done-"+label).Style(
							style.Width(13),
							style.Height(13),
							style.TextColor(accentInkColor),
							stepCheckEnterAttr,
						)
					})
					ui.Text(label).Style(
						style.FontSize(12),
						style.FontWeight(style.Semibold),
						style.FontFeatures("tnum"),
						style.SingleLine(true),
						style.TextColor(func() style.Color {
							if isActive() {
								return style.Palette.AccentText
							}
							if isDone() {
								return accentInkColor
							}
							return style.Palette.TextMuted
						}),
					)
				})
			})
			if i < len(steps)-1 {
				ui.Box().Key(fmt.Sprintf("step-line-%d", i)).Style(
					style.Width(16),
					style.Height(1),
					ui.Animate(colorTransition),
					style.Background(func() style.Color {
						if isDone() {
							return accentInkColor.Alpha(0.45)
						}
						return style.Palette.Border
					}),
				)
			}
		}
	})
}

func statusBadgeColors(t *ui.Theme, severity string, msgBlock, msgWarn string) (bg, fg style.Color) {
	if severity == msgBlock {
		if t.Dark {
			return style.Hex("#3B1F22"), style.Hex("#FCA5A5")
		}
		return style.Hex("#FEE2E2"), style.Hex("#DC2626")
	}
	if severity == msgWarn {
		if t.Dark {
			return style.Hex("#3A2E1B"), style.Hex("#FCD34D")
		}
		return style.Hex("#FEF3C7"), style.Hex("#D97706")
	}
	return t.Selection, accentInk(t)
}

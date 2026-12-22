package menu

import "github.com/getlantern/systray"

// menuItem 是菜单槽位所需的最小能力集合。测试用假实现替换原生 systray。
type menuItem interface {
	SetTitle(string)
	SetTooltip(string)
	Show()
	Hide()
	Enable()
	Disable()
	Checked() bool
	Check()
	Uncheck()
	Clicked() <-chan struct{}
}

// menuBackend 隔离全局 systray 单例，使分层布局、稳定槽位和点击接线可测。
type menuBackend interface {
	AddItem(title, tooltip string, checkable, checked bool) menuItem
	AddSeparator()
	SetTooltip(string)
}

type systrayBackend struct{}

func (systrayBackend) AddItem(title, tooltip string, checkable, checked bool) menuItem {
	var item *systray.MenuItem
	if checkable {
		item = systray.AddMenuItemCheckbox(title, tooltip, checked)
	} else {
		item = systray.AddMenuItem(title, tooltip)
	}
	return &systrayItem{MenuItem: item}
}

func (systrayBackend) AddSeparator() { systray.AddSeparator() }

func (systrayBackend) SetTooltip(text string) { systray.SetTooltip(text) }

type systrayItem struct {
	*systray.MenuItem
}

func (i *systrayItem) Clicked() <-chan struct{} { return i.MenuItem.ClickedCh }

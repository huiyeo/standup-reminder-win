# StandUpReminder · Windows 轻量原生久坐站立提醒

单文件绿色免安装的 Windows 后台提醒工具（仅约 2.3 MB，零外部依赖，无需管理员权限），帮助你在久坐后起身站立 5 分钟。

## 核心功能

- **Windows 原生 Toast 通知**：不抢占输入焦点，附带「开始站立 (5分钟)」「推迟 10 分钟」「跳过本次」三个操作按钮，自动遵循 Windows 专注助手/勿扰规则。
- **双阶段状态机闭环**：久坐倒计时 → 等待站立 → 点击后进入 5 分钟站立倒计时 → 站立完成自动通知并开启下一轮。
- **智能空闲 / 锁屏 / 休眠感知**：
  - 离开电脑（无键鼠操作、锁屏或休眠）满 5 分钟自动视为已休息，回来后重置久坐计时。
  - 短暂离开（1~5 分钟）自动暂停计时，回来后衔接剩余时间。
  - 若在「等待站立」时直接起身忘了点按钮，空闲满 5 分钟后自动兜底重置；若持续操作电脑未理会，每隔 5 分钟温柔提醒一次。
- **系统托盘轻量控制**：
  - 图标颜色实时反映状态：绿=久坐计时中、橙=等待站立、蓝=站立中、灰=已暂停；鼠标悬停显示精确剩余时间。
  - 右键菜单快速切换 30 / 45 / 60 / 90 分钟预设、打开自定义间隔弹窗、开关提示音、一键开关开机自启。

## 使用方法

1. 将 `StandUpReminder.exe` 放到任意固定文件夹（如 `D:\Tools\StandUpReminder\`）。
2. 双击运行，右下角托盘出现绿色小图标即开始计时（默认久坐 45 分钟、站立 5 分钟、推迟 10 分钟）。
3. 右键托盘图标 → 勾选「开机自启」即可随 Windows 登录静默启动。

## 配置文件

配置文件自动保存在 `%APPDATA%\StandUpReminder\config.json`，支持通过托盘「打开配置文件」手动修改并自动热重载：

```json
{
  "sit_minutes": 45,
  "stand_minutes": 5,
  "snooze_minutes": 10,
  "nag_minutes": 5,
  "idle_pause_seconds": 60,
  "sound_enabled": true
}
```

## 从源码构建

```bash
go test -v ./internal/...
GOOS=windows GOARCH=amd64 go build -ldflags="-H=windowsgui -s -w" -o StandUpReminder.exe ./cmd/standup-reminder
```

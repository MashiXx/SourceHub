# SourceHub

Ứng dụng desktop quản lý mã nguồn (Git, sau này thêm SVN), bố cục theo kiểu Fork. Go + Wails v2 + Svelte 5 + Tailwind v4.

Mốc hiện tại (milestone 1): mở nhiều repo theo tab, thay đổi cục bộ (stage/unstage/hủy theo tệp), commit + amend, lịch sử dạng danh sách (tải theo trang), xem diff hai bên / một cột, fetch / pull (merge hoặc rebase) / push (kèm force-with-lease có xác nhận) với tiến độ và nút hủy, tự làm mới khi tệp thay đổi, theme tối/sáng.

## Yêu cầu

- Windows 10/11 có WebView2 (có sẵn trên Windows 11)
- Git ≥ 2.30 trong PATH — https://git-scm.com/download/win
- Để build: Go ≥ 1.26, Node ≥ 20, Wails CLI: `go install github.com/wailsapp/wails/v2/cmd/wails@latest`

## Chạy khi phát triển

```bash
wails dev
```

Chỉ giao diện (dữ liệu giả, không cần backend): `cd frontend && npx vite` rồi mở http://localhost:5173 (`?welcome`, `?nogit`, `?theme=light`).

## Kiểm thử

```bash
go test ./...
cd frontend && npm test && npm run check
```

## Build bản phát hành

```bash
wails build -clean -trimpath -ldflags "-s -w"
```

Kết quả: `build/bin/SourceHub.exe` (một tệp, không cần cài).

## Phím tắt

| Phím | Tác dụng |
|---|---|
| Ctrl+O | Mở thư mục repo |
| Ctrl+W | Đóng tab |
| Ctrl+Tab / Ctrl+Shift+Tab | Chuyển tab |
| Ctrl+1 / Ctrl+2 | Thay đổi cục bộ / Lịch sử |
| F5 | Làm mới |
| Space / Enter | Stage / bỏ stage tệp đang chọn |
| Ctrl+Enter | Commit |

## Cấu trúc

- `internal/execx` — chạy tiến trình (Job Object để hủy cả cây tiến trình), hàng đợi ghi theo repo
- `internal/vcs` — kiểu dữ liệu chung; `internal/vcs/git` — cài đặt bằng git CLI
- `internal/detect` — nhận loại repo; `internal/watch` — theo dõi thay đổi tệp; `internal/settings` — `%APPDATA%\SourceHub\settings.json`
- `internal/app` — service được Wails bind cho frontend
- `frontend/src` — giao diện Svelte

Thiết kế: `docs/superpowers/specs/`, kế hoạch: `docs/superpowers/plans/`.

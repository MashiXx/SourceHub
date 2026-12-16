# SourceHub

Ứng dụng desktop quản lý mã nguồn cho **Git** và **SVN**, bố cục kiểu Fork. Chạy trên **Windows** và **macOS**. Go + Wails v2 + Svelte 5 + Tailwind v4.

## Tính năng

**Chung (Git + SVN)**
- Mở nhiều repo theo tab, tự làm mới khi tệp thay đổi, theme tối/sáng, giao diện tiếng Việt / English
- Thay đổi cục bộ: chọn/bỏ chọn, hủy thay đổi (có kiểm tra tệp không bị đổi giữa chừng), thêm / xóa / đổi tên tệp
- Commit (Git: amend), xem lại trước khi commit (danh sách tệp + diff + message)
- Lịch sử dạng đồ thị, tải theo trang, tìm theo message / tác giả / hash (SVN: số revision)
- Diff hai bên / một cột, diff ảnh (cạnh nhau, swipe, onion)
- Trình gộp xung đột ba chiều (ours | kết quả | theirs), F7 / Shift+F7 để chuyển xung đột
- Lịch sử một tệp và blame
- Bảng lệnh (Ctrl+Shift+P), nhảy tới nhánh (Ctrl+P)

**Không gian làm việc (Git + SVN)**
- Console (Ctrl+Shift+Y): chữ chạy liên tục khi lệnh đang chạy, mỗi lệnh một khối có ✓/✗ và thời gian; dòng tệp của update/pull tô màu theo loại, bấm vào thì nhảy tới tệp trong Explorer; tìm, lọc theo dự án, hiện cả lệnh nền. Mật khẩu, token và URL có thông tin đăng nhập luôn được che
- Project explorer (Ctrl+3): cây thư mục + bảng tệp kiểu SmartSVN với trạng thái local / remote, revision cuối, thư mục tương đối (SVN: tác giả, khóa); lọc theo tên, trạng thái, loại tệp, lưu riêng từng dự án; mượt với 10 000 tệp. Bấm đúp chỉ mở các loại tệp an toàn, tệp chạy được thì chỉ hiện trong thư mục
- Quản lý dự án: chọn kiểu Tab hoặc Danh sách (Xem ▸ Điều hướng dự án); danh sách có nhóm, kéo thả, tìm không dấu; giữ tối đa 10 dự án chạy ngầm; Chuyển dự án (Ctrl+Shift+O)
- Bố cục kéo thả: 9 khung kéo thả / gộp tab tự do; 3 mẫu (Cổ điển, Kiểu SmartSVN, Tập trung diff), lưu / đổi tên / xóa bố cục riêng (Xem ▸ Bố cục); ẩn / hiện từng khung, hiện lại đúng chỗ cũ (Xem ▸ Khung); bấm đúp tab để phóng to; F6 chuyển giữa các khung

**Git**
- Fetch / pull (merge hoặc rebase) / push (force-with-lease có xác nhận), có tiến độ và nút hủy
- Stage / unstage / hủy theo hunk hoặc từng dòng
- Nhánh và tag: tạo, checkout, đổi tên, xóa, đặt upstream, push / xóa tag trên remote
- Stash: lưu, apply, pop, xóa, xem tệp
- Merge, rebase, cherry-pick, revert, reset (soft/mixed/hard); thanh trạng thái khi đang dở thao tác với Continue / Skip / Abort
- Rebase tương tác (pick, reword, squash, fixup, drop, edit; kéo thả hoặc Alt+↑/↓)
- Submodule, worktree, Git LFS, quản lý remote
- Clone / init; **clone từ tài khoản GitHub** (danh sách repo của bạn; đăng nhập qua Git Credential Manager hoặc Personal Access Token — app không lưu token)

**SVN**
- Checkout, update (tới HEAD hoặc revision bất kỳ), commit theo changelist
- Branch / tag (svn copy), switch, merge (theo dải revision hoặc tự động, có chạy thử)
- Lock / unlock, changelist, thuộc tính (svn:ignore, svn:externals, svn:eol-style, svn:mime-type, svn:needs-lock…)
- Trình duyệt repository (cây thư mục + xem tệp) và đồ thị revision
- Hỗ trợ http(s)://, svn://, svn+ssh:// (qua SSH của hệ thống)

## Yêu cầu

- **Windows** 10/11 có WebView2 (có sẵn trên Windows 11), hoặc **macOS** 11 trở lên
- Git ≥ 2.30 trong PATH — https://git-scm.com/downloads (macOS: `xcode-select --install` hoặc Homebrew)
- SVN ≥ 1.8 nếu dùng repo SVN — Windows: TortoiseSVN (chọn cài "command line client tools") hoặc SlikSVN; macOS: `brew install subversion`
- Git LFS (tùy chọn) — https://git-lfs.com
- Để build: Go ≥ 1.26, Node ≥ 20, Wails CLI: `go install github.com/wailsapp/wails/v2/cmd/wails@latest`

## Cài trên macOS

Bản `.dmg` được build bởi GitHub Actions (workflow **macos**, artifact `SourceHub-macos-universal`, chạy được trên cả Apple Silicon và Intel). Bản này **chưa được ký số** bởi Apple, nên lần đầu mở:

1. Kéo `SourceHub.app` vào thư mục Applications.
2. Chuột phải vào app → **Open** → **Open** (chỉ cần làm một lần).
   Hoặc chạy trong Terminal: `xattr -dr com.apple.quarantine /Applications/SourceHub.app`

Muốn bỏ hẳn cảnh báo này cần tài khoản Apple Developer để ký và notarize (xem ghi chú trong `.github/workflows/macos.yml`).

## Chạy khi phát triển

```bash
wails dev
```

Chỉ giao diện (dữ liệu giả, không cần backend): `cd frontend && npx vite` rồi mở http://localhost:5173 (`?welcome`, `?nogit`, `?theme=light`, `?os=darwin`).

## Kiểm thử

```bash
go build ./... && go vet ./... && go test ./...
GOOS=darwin GOARCH=arm64 CGO_ENABLED=0 go vet ./...    # kiểm tra biên dịch cho macOS từ Windows
cd frontend && npm run check && npm test
npx playwright test -c e2e/playwright.config.ts --grep-invert perf
```

## Build bản phát hành

Windows:

```bash
wails build -clean -trimpath -ldflags "-s -w"
```

Kết quả: `build/bin/SourceHub.exe` (một tệp, không cần cài).

macOS: Wails không build chéo từ Windows được; dùng GitHub Actions (`.github/workflows/macos.yml`) hoặc trên máy Mac chạy `wails build -platform darwin/universal -clean -trimpath`.

## Phím tắt

Trên macOS, `Ctrl` đổi thành `⌘` (trừ Ctrl+Tab và Ctrl+\`). Xem toàn bộ trong app: **Ctrl+/**.

| Phím | Tác dụng |
|---|---|
| Ctrl+O | Mở thư mục repo |
| Ctrl+W | Đóng tab |
| Ctrl+Tab / Ctrl+Shift+Tab | Chuyển tab |
| Ctrl+1 / Ctrl+2 / Ctrl+3 | Thay đổi cục bộ / Lịch sử / Duyệt tệp (Explorer) |
| Ctrl+Shift+O | Chuyển dự án |
| Ctrl+Shift+Y | Mở / đóng Console |
| F6 / Shift+F6 | Khung tiếp / trước |
| Bấm đúp tab khung | Phóng to / khôi phục khung (Esc cũng khôi phục) |
| Delete (trên tab khung) | Ẩn khung |
| Ctrl+Shift+P | Bảng lệnh |
| Ctrl+P | Nhảy tới nhánh |
| F5 | Làm mới |
| Ctrl+Shift+F / Ctrl+Shift+L / Ctrl+Shift+K | Fetch / Pull / Push |
| Ctrl+Shift+S / Ctrl+Shift+U | Stage tất cả / bỏ stage tất cả |
| Ctrl+Shift+C | Tới ô commit |
| Ctrl+Enter | Commit |
| Space / Enter | Stage / bỏ stage tệp đang chọn |
| S / U / Delete (trong diff) | Stage / bỏ stage / hủy dòng đang chọn |
| ] / [ (trong diff) | Hunk tiếp / trước |
| F7 / Shift+F7 | Xung đột tiếp / trước |
| Ctrl+Shift+E | Mở trong File Explorer / Finder |
| Ctrl+\` | Mở terminal |
| Ctrl+= / Ctrl+- / Ctrl+0 | Phóng to / thu nhỏ / về mặc định |
| F11 | Toàn màn hình |
| Ctrl+/ | Danh sách phím tắt |

## Cấu trúc

- `internal/execx` — chạy tiến trình (Windows: Job Object để hủy cả cây tiến trình), hàng đợi ghi theo repo
- `internal/vcs` — kiểu dữ liệu chung và các interface mở rộng (`ext.go`); `internal/vcs/git`, `internal/vcs/svn` — cài đặt bằng CLI
- `internal/github` — gọi GitHub API (chỉ tới https://api.github.com)
- `internal/detect` — nhận loại repo; `internal/watch` — theo dõi thay đổi tệp; `internal/settings` — `%APPDATA%\SourceHub\settings.json` và `layouts.json` (bố cục), macOS: `~/Library/Application Support/SourceHub`
- `internal/app` — service được Wails bind cho frontend
- `frontend/src` — giao diện Svelte

Thiết kế: `docs/superpowers/specs/`, kế hoạch: `docs/superpowers/plans/`, nhật ký thay đổi và quyết định: `docs/nhat-ky-thay-doi.md`, đánh giá: `docs/reviews/`.

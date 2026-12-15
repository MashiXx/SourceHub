# Thiết kế: Source Control Client (Git + SVN) — Go + Wails + Svelte

Ngày: 2026-12-15
Thư mục dự án: `d:\mashicode\ControlSVN`

## 1. Mục đích và lý do

Xây dựng một ứng dụng desktop quản lý mã nguồn, tương tự Fork (Git) và SmartSVN (SVN), dùng chung một giao diện cho cả Git lẫn SVN.

- Người dùng mở một thư mục project, app **tự nhận biết** đó là Git hay SVN và dùng đúng thao tác cho loại đó.
- Người dùng chính hiện dùng **Git nhiều hơn SVN**, nên Git được làm đầy đủ trước.
- Yêu cầu chính: **app nhẹ**, giao diện **đẹp và hiện đại**. Bố cục và cách dùng **học theo Fork / SmartSVN**.

## 2. Mục tiêu / Không làm / Phản mục tiêu

**Mục tiêu**
- Một app cho cả Git và SVN, tự nhận loại repo.
- Mở nhiều repo cùng lúc, mỗi repo một tab.
- Đủ tính năng Git hằng ngày ở mức Fork (xem mục 6), sau đó đến SVN ở mức SmartSVN.
- File cài đặt nhỏ, khoảng 10–20MB (chưa tính svn portable đóng gói kèm). Khởi động nhanh, dùng ít RAM.
- Mượt với repo lớn: hàng chục nghìn commit và hàng nghìn file thay đổi.

**Không làm (ít nhất trong các giai đoạn đầu)**
- Không tự cài đặt giao thức Git hay SVN. Mọi thao tác đều gọi `git` hoặc `svn` CLI.
- Không tích hợp các nền tảng code review (GitHub PR, GitLab MR, ...) ở giai đoạn 1–3.
- Không hỗ trợ VCS khác như Mercurial hay Perforce.
- Không đặt mục tiêu RAM dưới mức thông thường của WebView2 (khoảng 80–150MB khi chạy).

**Phản mục tiêu (có chạy được nhưng vẫn coi là thất bại)**
- App nặng như Electron, hoặc giật lag khi cuộn log, danh sách file hay diff lớn.
- Giao diện nhìn "kiểu công cụ cũ", không hiện đại.
- Thao tác làm hỏng hoặc mất dữ liệu repo: thao tác nguy hiểm không hỏi xác nhận, hoặc chạy sai lệnh vì nhận nhầm loại repo.
- Sao chép nguyên tài sản thương hiệu của Fork/SmartSVN (logo, icon, tên). Chỉ học theo bố cục và luồng làm việc.

## 3. Ràng buộc

- Ngôn ngữ backend: **Go**. Framework desktop: **Wails** (dùng WebView2 trên Windows). Frontend: **Svelte + TypeScript + Tailwind**.
- Nền tảng chính: **Windows 11** (máy người dùng). Code viết theo hướng chạy được trên nhiều hệ điều hành (Wails hỗ trợ Mac/Linux), nhưng chỉ kiểm thử và đóng gói Windows trước.
- Git: dùng `git` có sẵn trên máy (yêu cầu ≥ 2.30). Nếu không tìm thấy thì báo rõ và hướng dẫn cài.
- SVN: đóng gói kèm một bản `svn` portable (ví dụ bản command-line của SlikSVN hoặc TortoiseSVN). Nếu máy đã có `svn` trong PATH thì ưu tiên dùng bản đó.
- Xác thực:
  - Git: dựa vào credential helper của git (Git Credential Manager) và SSH agent của hệ thống. App không tự lưu mật khẩu Git.
  - SVN: dùng cache xác thực của chính `svn`. Khi cần nhập thông tin, app hiện hộp thoại rồi truyền `--username/--password` một lần.

## 4. Các phương án đã cân nhắc

| Phương án | Đánh đổi | Kết luận |
|---|---|---|
| C# + WPF/Avalonia | Làm giao diện desktop nhanh nhất, nhưng không theo hướng Go mà người dùng muốn | Loại |
| Rust + Tauri | Rất nhẹ, nhưng người dùng chọn Go | Loại |
| Go + Fyne | Chỉ một ngôn ngữ, nhưng giao diện đơn giản, khó làm đẹp, không có component diff | Loại vì trái mục tiêu "đẹp" |
| Go + Gio | Nhanh, nhưng phải tự viết mọi widget nên tốn thời gian gấp nhiều lần | Loại |
| **Go + Wails + Svelte** | Nhẹ (dùng WebView2), giao diện web hiện đại, có sẵn CodeMirror cho diff. Phải viết hai ngôn ngữ | **Người dùng đã chọn** |

Truy cập VCS:
- **Gọi CLI (`git`, `svn --xml`)**: mình chọn. Ổn định, đủ tính năng, cùng cách Fork đang làm.
- go-git: đã loại vì chậm với repo lớn và thiếu merge/rebase đầy đủ.
- Bind thư viện C của SVN: đã loại vì phức tạp và phải dùng cgo.

## 5. Kiến trúc

```
Svelte UI (TypeScript)
   │  Wails bindings (gọi hàm Go) + Wails events (Go đẩy cập nhật lên)
Go backend
   ├── app/        : quản lý tab/repo đang mở, cài đặt, danh sách repo gần đây
   ├── vcs/        : interface chung (Repository) + kiểu dữ liệu chung
   │    ├── git/   : cài đặt bằng git CLI (porcelain v2, --format tùy biến, -z)
   │    └── svn/   : cài đặt bằng svn CLI (--xml)
   ├── detect/     : nhận loại repo (đi ngược lên thư mục cha tìm .git / .svn)
   ├── exec/       : chạy tiến trình, hủy lệnh, stream output, hàng đợi lệnh theo repo
   └── watch/      : theo dõi file thay đổi (fsnotify), debounce rồi refresh status
```

- **Nhận loại repo**: từ thư mục được mở, đi ngược lên các thư mục cha. Gặp `.git` (thư mục, hoặc file với worktree/submodule) thì là Git. Gặp `.svn` thì là SVN. Nếu cả hai cùng có thì chọn cái gần nhất. Nếu cùng cấp thì hỏi người dùng một lần rồi nhớ lựa chọn đó.
- **Interface chung** `Repository` gồm: Status, Stage/Unstage (Git), Commit, Log (phân trang), Diff (file/commit/so sánh), Branches/Tags, Update/Pull, Push, Merge, Revert, Resolve conflict, Blame, và một danh sách **Capabilities** để UI biết nên ẩn hay hiện tính năng (stash, rebase, staging chỉ có ở Git; lock, changelist, properties chỉ có ở SVN).
- **Thao tác chạy lâu** (fetch, pull, push, clone, checkout, update): chạy nền, hiện tiến độ qua events, có nút hủy.
- **Mỗi repo một hàng đợi lệnh ghi**, để tránh hai lệnh git ghi cùng lúc tranh nhau `index.lock`.
- **Hiệu năng**: log tải theo trang (ví dụ mỗi lần 500 commit), danh sách trên UI dùng **virtual scrolling**. Diff file lớn chỉ tải khi được chọn.

## 6. Tính năng theo giai đoạn

### Giai đoạn 1 — Git đầy đủ cho công việc hằng ngày
- Mở/clone/init repo. Danh sách repo gần đây. Nhiều tab.
- **Commit graph** (đồ thị nhánh có màu, như Fork), tìm kiếm commit theo nội dung/tác giả/hash.
- **Local changes**: unstaged/staged, stage/unstage theo file, theo **hunk** và theo **dòng**. Discard có xác nhận.
- Ô commit message, amend, xem lại commit trước khi gửi.
- **Diff viewer**: chế độ hai bên và chế độ một cột, tô màu cú pháp, đánh dấu thay đổi trong từng dòng. Xem diff ảnh (hai bên).
- Branch: tạo, checkout, đổi tên, xóa, theo dõi remote. Tag: tạo, xóa, push.
- Fetch / Pull (merge hoặc rebase) / Push (kèm force-with-lease, có xác nhận).
- Merge, rebase thường, cherry-pick, revert, reset (soft/mixed/hard, có xác nhận).
- Stash: tạo, apply, pop, xóa, xem nội dung.
- **Xử lý conflict**: merge 3 bên (ours | kết quả | theirs), chọn theo từng khối, sửa tay, đánh dấu đã xử lý.
- File history và blame.
- Theo dõi file thay đổi để tự refresh.

### Giai đoạn 2 — SVN cơ bản
- Checkout, nhận working copy, status, commit, update (theo revision), revert, add/delete/move/rename.
- Log (phân trang), diff, blame, file history.
- Xử lý conflict (dùng chung màn hình merge 3 bên), resolve.
- Cleanup.

### Giai đoạn 3 — SVN nâng cao + Git nâng cao
- SVN: branch/tag (copy), switch, merge (theo khoảng revision và reintegrate), lock/unlock, changelist, properties (svn:ignore, svn:externals), **repo browser**, revision graph.
- Git: interactive rebase (kéo thả sắp xếp, squash, sửa message), submodule, worktree, LFS, quản lý remote.

## 7. Giao diện

Bố cục học theo Fork:

```
┌─[Tab: GameClient (git)]─[Tab: Server (svn)]─[+]──────────────┐
│ ⟳ Fetch  ↓ Pull  ↑ Push  ⑂ Branch  ⊕ Stash        🔍 Search  │
├──────────────┬───────────────────────────────────────────────┤
│ Local Changes│  Đồ thị commit + danh sách commit              │
│ All Commits  │  (message, tác giả, ngày, hash)               │
│ ▾ Branches   ├───────────────────────────────────────────────┤
│ ▾ Remotes    │ Chi tiết commit / file thay đổi │ Diff viewer │
│ ▾ Tags       │                                  │             │
│ ▾ Stashes    │                                  │             │
└──────────────┴──────────────────────────────────┴─────────────┘
```

- Có **theme tối và sáng**, theo theme hệ thống. Font UI là Inter, font code là JetBrains Mono (đóng gói kèm).
- Các panel kéo được để đổi kích thước, app nhớ kích thước đã chỉnh.
- Mỗi tab có badge hiện loại repo (git/svn) và nhánh hoặc revision hiện tại.
- Phím tắt cho các thao tác chính, cùng một command palette (Ctrl+Shift+P).
- Icon dùng bộ mã nguồn mở (ví dụ Lucide). Logo và tên app là của riêng.
- Diff và merge dùng **CodeMirror 6** (merge view).

## 8. Đã quyết định cùng người dùng
- Backend Go, Wails, frontend Svelte.
- Hỗ trợ cả Git và SVN, tự nhận loại repo theo từng project.
- Giao diện theo bố cục Fork/SmartSVN.
- Git làm trước.

## 9. Mình tự quyết (người dùng có thể sửa)
- Gọi CLI thay vì dùng thư viện. Đóng gói kèm svn portable. Git lấy từ máy.
- Svelte (không dùng React), Tailwind, CodeMirror 6, Lucide icons.
- Windows trước, code giữ khả năng chạy trên nhiều hệ điều hành.
- Thứ tự giai đoạn như mục 6.
- Giai đoạn 1 làm theo từng lát dùng được ngay. Mốc đầu tiên là "thay được Fork cho việc commit/pull/push hằng ngày": tab repo, local changes, stage theo file, commit, fetch/pull/push, log dạng danh sách, diff. Sau đó mới đến graph, stage theo dòng, merge 3 bên, rebase, stash.
- SVN: hỗ trợ http(s) và svn:// trước. svn+ssh dùng cấu hình SSH của hệ thống, để sang giai đoạn 2 hoặc 3.
- Tên app tạm thời là "ControlSVN", đổi sau được.

## 10. Để người xây dựng tự quyết
- Cấu trúc thư mục frontend, quản lý state (Svelte stores), thư viện virtual list.
- Thuật toán vẽ commit graph (khuyến nghị: tính lane ở Go, vẽ bằng canvas/SVG ở UI).
- Định dạng file lưu cài đặt (JSON trong `%APPDATA%`).
- Chiến lược test: unit test cho parser output git/svn bằng output mẫu, integration test trên repo tạm tạo bằng script.

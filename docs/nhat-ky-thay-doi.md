# Nhật ký thay đổi và quyết định — hoàn thiện lộ trình SourceHub

Bắt đầu: 2026-12-16. Nhánh: `feat/complete-roadmap`.
Kế hoạch chi tiết: [docs/superpowers/plans/2026-12-16-roadmap-completion.md](superpowers/plans/2026-12-16-roadmap-completion.md).

Bạn yêu cầu làm hết phần còn thiếu và chỉ kiểm tra ở giai đoạn cuối, nên mọi quyết định trong quá trình làm đều do mình tự đưa ra. Mỗi quyết định được ghi lại ở đây kèm lý do, để bạn có thể xem lại và yêu cầu đổi.

---

## Quyết định chung (trước khi bắt đầu)

**Q0.1 — Commit phần sửa vòng review Codex 3 trước khi làm tính năng mới.**
Lý do: phần sửa này (58 file sửa, 17 file mới) đang nằm trong working tree mà chưa được commit. Nếu làm tính năng mới chồng lên thì không còn tách bạch được hai phần. Trước khi commit, mình đã chạy lại toàn bộ kiểm tra: `go build/vet/test` qua hết, `svelte-check` 0 lỗi, 234 unit test frontend qua, và 54/58 e2e qua. 4 test so ảnh chụp bị lệch; mình mở ảnh ra xem thì thấy lệch là do dữ liệu giả lập (dev-mock) ở vòng 3 đã đổi nội dung commit, chứ giao diện không vỡ, nên mình cập nhật ảnh mẫu. Commit: `97693bc`.

**Q0.2 — Làm trên nhánh `feat/complete-roadmap`, không commit thẳng vào `main`.**
Lý do: khối lượng thay đổi rất lớn và bạn chỉ duyệt ở cuối. Để trên nhánh riêng thì bạn có thể xem toàn bộ bằng `git diff main...feat/complete-roadmap`, và bỏ đi dễ dàng nếu không ưng. Mỗi task là một commit riêng, nên bạn cũng có thể revert từng phần.

**Q0.3 — Không dừng lại chờ duyệt kế hoạch.**
Lý do: bạn đã nói rõ là chỉ kiểm tra ở giai đoạn cuối. Kế hoạch vẫn được viết ra file để bạn đọc lại.

**Q0.4 — Tính năng mới được thêm dưới dạng "interface tuỳ chọn" cùng cờ Capabilities.**
Lý do: code hiện tại đã làm như vậy với `Resolver`/`Cleaner`. Mỗi backend (Git/SVN) chỉ cài đặt phần mình hỗ trợ, còn UI đọc cờ để ẩn hoặc hiện tính năng. Cách này đúng với spec §5 ("Capabilities để UI biết nên ẩn hay hiện"). Nó cũng không phải sửa interface `Repository` chung, vốn là "hợp đồng" giữa các phần mà code ghi rõ là không được đổi.

**Q0.5 — Làm tuần tự từng task bằng subagent; sau mỗi task có một subagent khác review.**
Lý do: hầu hết các task đều sửa chung một số file (`app.go`, `commands.ts`, i18n, `Sidebar`), nên chạy song song sẽ xung đột liên tục. Review độc lập sau từng task giúp bắt lỗi mất dữ liệu sớm, thay vì dồn hết đến cuối.

**Q0.6 — Thứ tự thực hiện: hết Git giai đoạn 1 → SVN giai đoạn 2 → giai đoạn 3.**
Lý do: theo đúng spec §9 ("Git làm trước", thứ tự giai đoạn như §6). Màn hình merge 3 bên làm ở Task 6, dùng chung cho cả Git lẫn SVN, nên đặt nó trước phần SVN.

**Q0.7 — Sau khi xong tính năng mới chạy review Codex vòng 4–5.**
Lý do: theo thỏa thuận trước đó (tối đa 5 vòng, mục tiêu ≥ 8/10). Review sau khi có đủ tính năng thì mới phản ánh đúng sản phẩm cuối.

---

## Nhật ký theo task

(Mỗi task thêm một mục bên dưới: đã làm gì, quyết định + lý do, kết quả kiểm tra, điều chưa kiểm chứng.)

### Task 1 — Quản lý nhánh và tag (Git)

**Đã làm:**
- Backend: interface tuỳ chọn `vcs.RefManager` (file mới `internal/vcs/ext.go`), cài đặt cho Git trong `internal/vcs/git/refs.go`: tạo nhánh (có/không checkout), checkout (nhánh remote thì tạo nhánh local theo dõi), đổi tên, xoá (`-d`/`-D`), đặt/bỏ upstream, tạo tag (nhẹ hoặc annotated), xoá tag, push/xoá tag trên remote.
- 8 binding mới trong `internal/app/refs.go` (`CreateBranch`, `CheckoutBranch`, `RenameBranch`, `DeleteBranch`, `SetUpstream`, `CreateTag`, `DeleteTag`, `PushTag`), mỗi cái phát `repo:changed{refs:true}`.
- Mã lỗi mới (có chữ vi + en): `invalid_ref_name`, `branch_not_merged`, `checkout_would_overwrite`, `ref_exists`.
- Giao diện: component `ContextMenu` dùng chung (bàn phím đầy đủ, dựa trên `a11y/menu.ts`); menu chuột phải cho nhánh và tag trong Sidebar (cũng mở được bằng phím Menu / Shift+F10); nhấp đúp nhánh = checkout; nút "Nhánh" trên thanh công cụ; `BranchDialog` (tạo nhánh / tạo tag / đổi tên / đặt upstream); lệnh menu Repository › "Nhánh mới…", "Tag mới…"; chuột phải vào tiêu đề mục Branches/Tags cũng có "mới…".
- Mock (`dev-mock.ts`) có đủ 8 binding để e2e chạy được.

**Quyết định:** Thêm cờ mới `Capabilities.BranchOps` (thao tác nhánh) và `Capabilities.Tags`, thay vì dùng lại `Branches` — **Lý do:** `Branches` đang `true` cả với SVN (SVN cũng liệt kê nhánh/tag qua thư mục), nên nếu dùng nó thì giao diện SVN sẽ hiện menu "xoá nhánh" mà backend không làm được. Hai cờ mới của SVN là `false` (có test kiểm tra).

**Quyết định:** Đặt interface ở `internal/vcs/ext.go` và binding ở `internal/app/refs.go` (file riêng) — **Lý do:** các task sau cũng thêm interface tuỳ chọn; tách file giúp `app.go` và `types.go` không phình to, và giảm xung đột khi sửa.

**Quyết định:** Kiểm tra tên nhánh/tag bằng `git check-ref-format refs/heads/<tên>` (kèm chặn tên rỗng, bắt đầu bằng `-`, có khoảng trắng) trước khi gọi lệnh ghi — **Lý do:** dùng đúng luật của git thay vì tự viết lại; chặn `-x` để không bao giờ bị hiểu thành tuỳ chọn dòng lệnh. Các tham số khác (start point, tên remote) bắt đầu bằng `-` cũng bị từ chối. Phía giao diện có hàm `refNameProblem` chỉ để báo lỗi tức thì, backend vẫn kiểm tra lại.

**Quyết định:** `CheckoutBranch` quyết định "local / remote / detached" và chạy `git switch` trong cùng một job của hàng đợi ghi — **Lý do:** tránh tình huống trạng thái ref đổi giữa lúc kiểm tra và lúc chạy. Dùng `git switch --track origin/x` cho nhánh remote; tên khác (tag, commit) thì `--detach`.

**Quyết định:** Khi checkout nhánh remote mà đã có nhánh local trùng tên (thường gặp sau fetch), chuyển sang nhánh local đó nguyên trạng (không reset, không đổi upstream) và menu ghi "Checkout nhánh local …" — **Lý do:** trước đó git báo lỗi "branch already exists" và UI hiển thị sai thành `"origin/x" đã tồn tại`; reset nhánh local có thể làm mất commit.

**Quyết định:** Nhận diện lỗi từ stderr của git (`would be overwritten` → `checkout_would_overwrite`, `not fully merged` → `branch_not_merged`, `already exists` → `ref_exists`); locale đã ép `LC_ALL=C` ở `NewRunner` nên chuỗi này ổn định — **Lý do:** git không có mã lỗi riêng cho các trường hợp này. Lỗi gốc vẫn được giữ trong `detail`.

**Quyết định:** Xoá nhánh luôn thử `-d` trước; nếu `branch_not_merged` thì hiện hộp thoại thứ hai "Xoá cưỡng bức" — **Lý do:** không bao giờ dùng `-D` mà người dùng chưa thấy cảnh báo mất commit. Xoá tag trên remote và xoá nhánh đều có hộp xác nhận kiểu nguy hiểm.

**Quyết định:** Thêm kiểu mutation `refs` vào `MutationGate` và chạy mọi thao tác ref qua `runMutation` — **Lý do:** để không chồng lên stage/commit đang chạy trong cùng repo (đúng quy tắc hiện có "mỗi repo một mutation").

**Quyết định:** Tạo `ContextMenu.svelte` mới thay vì sửa menu nội tuyến của `FileList` — **Lý do:** `FileList` có menu riêng gắn chặt với danh sách ảo hoá và đã được review a11y; refactor nó sang component mới có rủi ro hồi quy mà không thuộc phạm vi task. Component mới dùng cùng `popupMenu` và cùng kiểu dáng (hover, vòng focus). Có thể gộp lại ở lần dọn dẹp sau.

**Quyết định:** Dòng nhánh/tag trong Sidebar đổi từ `<div>` sang `<button>` — **Lý do:** để đi được bằng bàn phím (Tab, Enter = checkout, Shift+F10 = menu) và đọc được bằng screen reader; trước đó các dòng này không focus được.

**Quyết định:** Dùng một `BranchDialog` cho cả tạo nhánh, tạo tag, đổi tên, đặt upstream (chế độ `mode`) — **Lý do:** bốn form gần giống nhau (một ô tên + tuỳ chọn); một component giữ giao diện nhất quán và tránh lặp code. Tag có thêm ô ghi chú (có ghi chú → annotated tag).

**Quyết định:** Không thêm mục Merge/Rebase vào menu — **Lý do:** thuộc Task 5.

**Quyết định:** Chưa gán phím tắt cho "Nhánh mới…"/"Tag mới…" — **Lý do:** tránh đụng phím tắt hiện có; truy cập được từ menu, nút thanh công cụ và chuột phải.

**Kết quả kiểm tra:**
- Go: test mới trong `internal/vcs/git/refs_test.go` (tạo/checkout, checkout remote tạo tracking, đổi tên, xoá nhánh chưa merge cần force, tên sai, tag annotated + xoá, push/xoá tag remote, set upstream, checkout bị chặn bởi thay đổi chưa commit). Đã thấy RED (không biên dịch được) rồi GREEN.
- Frontend: `ref-names.test.ts` (20 test); e2e mới `e2e/refs.spec.ts` (tạo nhánh qua dialog, nhấp đúp checkout, Shift+F10 + đổi tên, Esc trả focus, xoá nhánh chưa merge → force, push tag, SVN không có menu, lỗi checkout được dịch).

Toàn bộ cổng kiểm tra qua: `go build/vet/test`, `svelte-check` 0 lỗi/0 cảnh báo, 254 unit test, 65/65 e2e (không phải cập nhật ảnh mẫu: các ảnh chụp hiện có vẫn khớp sau khi thêm nút "Nhánh" trên thanh công cụ).

**Chưa kiểm chứng:** push/xoá tag với remote thật qua HTTPS/SSH có hỏi mật khẩu (test dùng remote bare cục bộ; push tag chạy với `GIT_TERMINAL_PROMPT=0` nên lỗi xác thực sẽ hiện nguyên văn). Chưa chạy thử trong cửa sổ Wails thật — chỉ chạy trên dev-mock trong trình duyệt. `ContextMenu` mới chưa được dùng cho `FileList`.

### Yêu cầu thêm (giữa chừng) — Icon ứng dụng mới, logo trên thanh tiêu đề trùng với icon

**Đã làm:**
- Thiết kế icon mới: chữ **S** (SourceHub) vẽ bằng một đồ thị commit. Hai cung tròn là dòng lịch sử, hai chấm ở hai đầu là commit, nút tròn có lõi xanh ở giữa là "hub", nơi Git và SVN gặp nhau. Nền là hình vuông bo góc kiểu Windows 11, màu xanh chuyển sắc (#5B8CFF → #2A47C9), cùng tông với màu nhấn của app.
- File gốc ở `build/icon/sourcehub.svg` (cỡ ≥ 32px) và `build/icon/sourcehub-small.svg` (bản riêng cho 16–24px), kèm `build/icon/render.cjs` để xuất PNG bằng Edge headless.
- `build/appicon.png` (1024px) và `build/windows/icon.ico` (9 cỡ: 16, 20, 24, 32, 40, 48, 64, 128, 256) thay cho chữ "W" mặc định của Wails.
- `AppLogo.svelte` (logo ở góc trên bên trái, màn hình chào, hộp About) dùng đúng hình này. Khi ≤ 24px thì dùng bản nhỏ, giống như trong file `.ico`.

**Quyết định:** vẽ tay bằng vector (SVG) thay vì nhờ Codex tạo ảnh — **Lý do:** icon phải rõ ở 16px và trùng khớp tuyệt đối với logo trong app. Ảnh do AI tạo (ảnh điểm ảnh) thường nhoè ở cỡ nhỏ và không thể dùng làm logo vector trong giao diện. Công cụ tra cứu logo có sẵn trả về gợi ý không liên quan, nên mình dựa theo nguyên tắc icon Windows 11/Fluent: một hình khối đậm, ít chi tiết, nền bo góc.

**Quyết định:** có một bản riêng cho cỡ nhỏ (nét dày hơn, bỏ lớp bóng sáng và lõi xanh của nút giữa) — **Lý do:** ở 16px những chi tiết đó biến thành vệt mờ. Mình đã phóng to bản 16px để xem từng điểm ảnh và vẫn đọc rõ chữ S. Trong file `.ico`, khung 16px là đúng bản vẽ này (đã kiểm tra từng điểm ảnh trùng khớp), không bị Windows tự thu nhỏ từ ảnh lớn.

**Quyết định:** lần thử đầu dùng hai cung 270° trông giống số "8"/chữ "g", nên mình mở cung còn khoảng 230° — **Lý do:** để hình đọc ra chữ S ngay.

**Ghi chú:** ảnh chụp mẫu e2e không phải cập nhật — logo chỉ chiếm vài chục điểm ảnh, dưới ngưỡng lệch 1% mà test cho phép, nên Playwright không ghi lại file nào.

**Chưa kiểm chứng:** chưa build file `.exe` để xem icon trên taskbar/Explorer (sẽ xem ở bước build cuối).

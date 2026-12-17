# Nhật ký thay đổi và quyết định — hoàn thiện lộ trình SourceHub

Bắt đầu: 2026-12-16. Nhánh: `feat/complete-roadmap`.
Kế hoạch chi tiết: [docs/superpowers/plans/2026-12-16-roadmap-completion.md](superpowers/plans/2026-12-16-roadmap-completion.md).

Bạn yêu cầu làm hết phần còn thiếu và chỉ kiểm tra ở giai đoạn cuối, nên mọi quyết định trong quá trình làm đều do mình tự đưa ra. Mỗi quyết định được ghi lại ở đây kèm lý do, để bạn có thể xem lại và yêu cầu đổi.

---

## Tổng kết (đọc phần này trước)

> **Cập nhật 2026-12-17 — nhánh `feat/workspace`:** thêm 4 tính năng không gian làm việc: console chữ chạy liên tục (`Ctrl+Shift+Y`), project explorer kiểu SmartSVN (`Ctrl+3`), quản lý dự án dạng danh sách có nhóm (`Ctrl+Shift+O`), và bố cục kéo thả có mẫu và lưu được (Xem ▸ Bố cục, Xem ▸ Khung). Đã review từng task và review toàn nhánh; chưa push. Thay đổi dễ thấy nhất: trong bố cục Cổ điển, Lịch sử thành tab cạnh Diff (hẹp hơn khoảng 380 px, bấm đúp tab để phóng to). Chi tiết, mọi quyết định kèm lý do và các điểm chưa kiểm chứng: xem mục **"Không gian làm việc (console, explorer, quản lý project, bố cục kéo thả)"** ở cuối file. Phần tổng kết bên dưới là của lộ trình trước (`feat/complete-roadmap`).

**Trạng thái:** đã làm xong toàn bộ lộ trình: Git giai đoạn 1, SVN giai đoạn 2 và 3, các tính năng của giai đoạn 3, cùng ba yêu cầu bạn thêm giữa chừng (icon ứng dụng, clone từ GitHub, bản macOS). Nhánh `feat/complete-roadmap` có khoảng 60 commit và thay đổi hơn 300 file (khoảng +41k / −0.8k dòng). Nhánh này đã được merge vào `main` và push lên GitHub.

| Phần | Nội dung chính | Đã review |
|---|---|---|
| Task 1 | Nhánh / tag: tạo, checkout, đổi tên, xóa, upstream, push tag | ✔ |
| Task 2 | Đồ thị commit có màu, tìm theo message / tác giả / hash | ✔ |
| Task 3 | Stage / unstage / hủy theo hunk và từng dòng | ✔ |
| Task 4 | Stash | ✔ |
| Task 5 | Merge, rebase, cherry-pick, revert, reset + thanh "đang dở thao tác" | ✔ |
| Task 6 | Trình gộp xung đột 3 chiều (Git + SVN) | ✔ |
| Task 7 | Lịch sử tệp, blame | ✔ |
| Task 8 / 8B | Clone, init; kết nối GitHub và clone từ danh sách repo | ✔ |
| Task 9 | Bảng lệnh, diff ảnh, xem lại trước khi commit | ✔ |
| Task 10 | SVN: update tới revision bất kỳ, thêm / xóa / đổi tên tệp | ✔ |
| Task 11 | SVN: branch/tag, switch, merge, lock, changelist, thuộc tính | ✔ |
| Task 12 | SVN: trình duyệt repository, đồ thị revision | ✔ |
| Task 13 | Git: rebase tương tác | ✔ (3 vòng sửa) |
| Task 14 | Git: submodule, worktree, LFS, remote | ✔ |
| Task 16 | Sẵn sàng cho macOS: CI build `.dmg`, phím ⌘, Finder | ✔ (chưa chạy trên Mac thật) |
| Review toàn nhánh | Sửa: chặn phím tắt khi có hộp thoại mở, giao thức clone/submodule, che URL trong lỗi | ✔ |
| Codex vòng 4 | Sửa an toàn khi hủy thay đổi, xem lại trước commit, trình gộp, theme mới | ✔ |

**Điểm Codex qua các vòng** (một reviewer độc lập, chấm thang 10):

| Vòng | 1 | 2 | 3 | 4 | 5 |
|---|---|---|---|---|---|
| Điểm | 6.1 | 6.7 | 7.0 | 7.2 | 7.5 |

Vòng 5 được **7.5/10**, chưa tới 8. Theo giới hạn 5 vòng bạn đặt, mình dừng vòng lặp sửa–chấm ở đây. Sau vòng 5, mình chỉ sửa thêm 2 lỗi rõ ràng và rẻ:
- Một job trong hàng đợi ghi bị panic có thể làm sập app. Giờ panic được trả về thành lỗi `internal`, và hàng đợi vẫn chạy tiếp các job sau.
- Ô chọn giới hạn của đồ thị revision dùng `id` trùng nhau khi mở nhiều tab.

Các điểm theo từng mảng ở vòng 5:

| Mảng | Điểm |
|---|---|
| Giao diện tổng | 6.5 (tối 7.0, sáng 6.0) |
| Trải nghiệm | 7.3 |
| Backend | 7.8 |
| Frontend | 7.2 |
| Hiệu năng | 8.0 |
| Kiểm thử | 7.9 |
| Đa ngôn ngữ / trợ năng | 7.4 |

Báo cáo đầy đủ: [docs/reviews/codex-review-5.md](reviews/codex-review-5.md).

**Việc còn mở theo Codex vòng 5** (mình chưa làm, bạn chọn cái nào muốn làm tiếp):
1. **Xem lại trước commit chưa "khóa" đúng nội dung sẽ commit.** Khi amend, hộp thoại hiện các thay đổi của HEAD và phần đã stage thành hai nhóm riêng, chưa hiện kết quả gộp. Cũng chưa có bước kiểm tra lại trong hàng đợi ghi để chắc rằng index không đổi giữa lúc xem và lúc commit.
2. **Giao diện màn hình làm việc vẫn hơi phẳng**, nhất là theme sáng: các vùng gần như cùng màu nhau. Codex đề xuất đổi `--surface-0` và `--surface-2`, bỏ nền của các thanh tiêu đề pane, dùng chung kiểu nút cho mọi hộp thoại, và làm ô chọn dòng trong diff to hơn (14px). Phần này cần bạn nhìn và quyết, vì đẹp hay không là ý kiến của bạn.
3. **Kích thước pane đã lưu có thể vượt quá cửa sổ** khi thu nhỏ cửa sổ hoặc chuyển sang màn hình nhỏ hơn (`SplitPane.svelte`).
4. **Nút "Xem trong Lịch sử" của revision SVN** vẫn bật cả khi revision không thuộc lịch sử working copy. Lúc đó bấm vào không có gì xảy ra, cũng không có thông báo.
5. **Lệnh trong menu và bảng lệnh không kiểm tra lại điều kiện ngay lúc chạy.** Backend vẫn kiểm tra nên không hỏng dữ liệu, nhưng có thể hiện lỗi thay vì báo "lệnh không còn dùng được".
6. **Kiểm thử trên máy thật:** bản đóng gói, máy Mac, trình đọc màn hình, và `go test -race` (xem danh sách "Chưa kiểm chứng" bên dưới).

**Kiểm thử ở lần chạy cuối:**
- `go build`, `go vet` và `go test ./...` đều qua, cả khi biên dịch cho macOS.
- `svelte-check`: 0 lỗi.
- vitest: 421 test qua.
- Playwright: 186 e2e qua, trong đó có 12 ảnh so sánh giao diện và kiểm tra độ tương phản.

**Chưa kiểm chứng được** (ở đây không có môi trường để thử, bạn nên thử khi duyệt):
- Chạy bản `.exe` đóng gói thật trong cửa sổ WebView2. e2e chạy giao diện trên trình duyệt với dữ liệu giả lập, còn test Go chạy với git/svn thật.
- Giao diện macOS trên máy thật: cửa sổ, đèn giao thông, phím ⌘, Keychain. Bộ test Go đã qua hết trên máy Mac của GitHub CI, nhưng chưa ai mở app lên dùng thử.
- Đăng nhập GitHub thật qua Git Credential Manager hoặc PAT, và tài khoản có rất nhiều repo.
- Server SVN qua `http(s)://` và `svn+ssh://`. Test chỉ dùng repo `file://` cục bộ.
- Trình đọc màn hình (Narrator, NVDA) và chế độ High Contrast của Windows.
- Màn hình được Windows phóng to thật 125% / 150%. Ảnh chụp chỉ dùng hệ số phóng của trình duyệt.
- Go race detector: trên máy này không có cgo nên không chạy được `-race`.

**Cách làm:**
- Mỗi task do một agent riêng viết, sau đó một agent khác review. Nếu review thấy lỗi thì sửa rồi review lại, tối đa 5 vòng.
- Cuối cùng có một review toàn nhánh trên model mạnh nhất, rồi đến Codex chấm.
- Khi bạn yêu cầu làm nhanh hơn, các task độc lập được chạy song song trên git worktree riêng, rồi mình merge lại và chạy lại toàn bộ test sau mỗi lần merge.
- Theo giới hạn bạn đặt, Codex chỉ chạy tối đa 5 vòng; vòng 5 là vòng cuối.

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

**Q0.8 — (yêu cầu thêm 16/12) Clone từ GitHub kèm danh sách repo của tài khoản → thêm Task 8B, làm ngay sau Task 8 (clone/init).**
Lý do xếp chỗ: tính năng này dùng lại luồng clone của Task 8.
Cách đăng nhập: app hỏi **Git Credential Manager** (có sẵn trong Git for Windows) qua `git credential fill`.
- Nếu bạn đã từng push/pull GitHub trên máy, GCM trả lại token sẵn có mà không hỏi gì.
- Nếu chưa, GCM tự mở trang đăng nhập chính thức của GitHub.
- Dự phòng: bạn dán Personal Access Token. Token được cất vào kho mật khẩu của hệ điều hành thông qua git; app không giữ bản riêng, trong cài đặt chỉ lưu tên tài khoản.

Lý do chọn cách đăng nhập này:
- Spec §3 yêu cầu "app không tự lưu mật khẩu Git, dựa vào credential helper".
- Cách thông thường là OAuth riêng của app, nhưng cách đó cần đăng ký OAuth App trên GitHub để có client ID, mà dự án chưa có.
- "Ngắt kết nối" chỉ làm app quên tài khoản, không xoá thông tin đăng nhập khỏi GCM, để `git push` của bạn vẫn chạy bình thường.

Spec §2 có ghi "không tích hợp GitHub/GitLab ở giai đoạn 1–3". Mình hiểu câu đó là nói về review code (pull request); lấy danh sách repo để clone không thuộc loại đó, và bạn yêu cầu trực tiếp.

**Q0.9 — (yêu cầu thêm 16/12) Build thêm bản macOS → thêm Task 16, làm sau các tính năng chính.**
Cách làm cho cả hai bản cùng ổn:
- Một bộ code chung. Phần riêng từng hệ điều hành nằm trong file `_windows.go` / `_other.go`; giao diện tự đổi theo hệ điều hành (nút cửa sổ, phím ⌘, menu hệ thống, Finder).
- Từ Task 6 trở đi, mỗi task phải qua thêm bước biên dịch cho macOS (`GOOS=darwin go vet ./...`), để code mới không phụ thuộc vào Windows. Mình đã chạy thử với code hiện tại: qua, không lỗi.
- GitHub Actions build cả hai bản: `.exe` cho Windows và `.dmg` universal (cả Intel lẫn Apple Silicon) cho macOS.

Lý do: Wails không build chéo từ Windows sang macOS được, và ở đây không có máy Mac để chạy thử. Bạn sẽ test trên Mac sau (bạn đã đồng ý). Bản macOS ban đầu chưa được ký số, nên khi mở lần đầu phải chuột phải → Open; muốn bỏ cảnh báo này thì cần tài khoản Apple Developer.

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

### Task 2 — Đồ thị commit có màu và tìm kiếm commit

**Đã làm:**
- Cột đồ thị SVG trong view Lịch sử (Git và SVN): mỗi commit là một nút tròn trên "làn" (lane), các đường nối cha–con, merge nhiều cha (kể cả octopus) và điểm rẽ nhánh. Commit merge vẽ nút rỗng. 8 màu làn là token `--graph-0..7` trong cả giao diện tối và sáng (độ tương phản ≥ 3:1 trên surface, hover và selection; đã thêm nhóm kiểm tra vào `e2e/contrast.spec.ts`).
- `frontend/src/lib/views/graph-layout.ts`: thuật toán chia làn thuần (pure), tính tăng dần theo từng trang 500 commit; `extendGraph` chỉ tính phần trang mới thêm, tính lại toàn bộ khi đầu danh sách thay đổi (commit mới, rebase).
- Ô tìm kiếm trên đầu danh sách lịch sử (Ctrl+F để focus, Enter áp dụng ngay, Esc xoá) và danh sách chọn kiểu tìm: Tất cả / Mô tả / Tác giả / Mã commit.
- Backend: `vcs.LogQuery` thêm `Search`, `SearchKind`, `All`. Git: `--grep`/`--author` với `-i --fixed-strings`; tìm mã bằng `git rev-parse --verify <tiền tố>^{commit}`. SVN: `svn log --search` phía máy chủ.

**Quyết định:** tính bố cục làn ở frontend — **Lý do:** dữ liệu `parents` đã có sẵn trong mỗi commit, bố cục tăng dần theo trang không cần lưu trạng thái ở backend, và cùng một mã chạy cho cả Git lẫn SVN (SVN là một làn duy nhất).

**Quyết định:** `LogQuery.All` mặc định `false` (chỉ HEAD) ở backend, frontend truyền `all: true` tường minh — **Lý do:** mọi nơi gọi cũ (test, benchmark, `App.Log` trong test) giữ nguyên hành vi; chỉ History cần đồ thị toàn repo.

**Quyết định:** "tất cả ref" dùng `HEAD --branches --tags --remotes` thay vì `--all`, kèm `--topo-order` — **Lý do:** `--all` kéo theo `refs/stash` và các ref nội bộ làm đồ thị nhiễu; `--topo-order` bảo đảm con luôn đứng trước cha (thuật toán chia làn cần điều này, thứ tự mặc định có thể sai khi đồng hồ commit lệch). Chỉ bật khi `All`, nên truy vấn thường không chậm hơn.

**Quyết định:** kiểu tìm "Tất cả" của Git chạy hai truy vấn `git log` (mô tả, tác giả) cộng tra mã, rồi gộp theo thời gian, bỏ trùng — **Lý do:** git AND các cờ `--grep` và `--author` chứ không OR; gộp phía ứng dụng cho kết quả đúng ngữ nghĩa "khớp bất kỳ". Mỗi nguồn lấy `skip+limit` kết quả đầu nên phân trang vẫn đúng; chi phí chỉ phát sinh khi đang tìm kiếm.

**Quyết định:** mã commit chỉ được coi là tiền tố khi toàn ký tự hex dài 4–40; không tìm thấy hoặc mơ hồ thì trả về danh sách rỗng chứ không báo lỗi — **Lý do:** gõ dở dang là chuyện bình thường, không nên hiện lỗi đỏ.

**Quyết định:** SVN tìm phía máy chủ bằng `svn log --search` (không lọc phía client trên các trang đã tải như brief nêu) và áp dụng qua `LogQuery.Search`; lấy `skip+limit` kết quả rồi cắt trang — **Lý do:** lọc client chỉ thấy các trang đã tải (500 revision đầu), bỏ sót phần còn lại; `--search` lọc trên toàn bộ lịch sử. Cách này không dùng và không làm hỏng bộ nhớ đệm ranh giới trang của log thường (đã có test). `--search` của SVN tìm trên tác giả, mô tả và ngày nên mọi kiểu trừ "Mã commit" đều hoạt động như "Tất cả"; kiểu "Mã commit" tra thẳng số revision ("12" hoặc "r12").

**Quyết định:** kết quả tìm kiếm không mang `parents` (SVN) và đồ thị bị ẩn trong lúc lọc (Git) — **Lý do:** danh sách đã lọc có khoảng trống, cha không nằm cạnh con, vẽ làn sẽ gây hiểu nhầm. Ô tìm hiện dòng nhắc "đồ thị tạm ẩn". Xoá tìm kiếm là đồ thị trở lại.

**Quyết định:** tìm kiếm có debounce 300 ms, Enter áp dụng ngay; Ctrl+F chỉ hoạt động khi view Lịch sử đang hiển thị — **Lý do:** tránh gọi git mỗi phím gõ; View ẩn vẫn được gắn (mounted) nên phải kiểm tra `offsetParent`, nếu không Ctrl+F ở tab Thay đổi sẽ bị nuốt.

**Quyết định:** cột đồ thị rộng tối đa 12 làn (tối thiểu 2), phần dư bị cắt — **Lý do:** repo có hàng chục nhánh song song sẽ lấn hết cột mô tả; 12 làn đủ cho đa số.

**Quyết định:** dev-mock lịch sử lớn (`?bigrepo`) thêm một commit merge cứ mỗi 10 commit — **Lý do:** lịch sử tuyến tính là trường hợp rẻ nhất của đồ thị; đo hiệu năng cần có nhánh thật.

**Kết quả kiểm tra:**
- Go: `TestLogSearchByMessage`, `TestLogSearchByAuthor`, `TestLogSearchByHashPrefix`, `TestLogAllRefsIncludesOtherBranches` (Git) và `TestLogSearch` (SVN). Đã thấy RED (kết quả không lọc / thiếu nhánh) rồi GREEN.
- Frontend: `graph-layout.test.ts` (tuyến tính, merge, octopus, nhánh mới, tăng dần = một lượt, 10.000 commit < 50 ms — thực tế ~18 ms), `history-store.test.ts` (đổi truy vấn, bỏ phản hồi cũ, đồ thị tăng dần); e2e mới `e2e/graph.spec.ts` (nút trên mỗi hàng, Ctrl+F, lọc, ẩn/hiện đồ thị).
- Hiệu năng (`npm run e2e:perf`, 10.000 commit mock có merge, đồ thị bật): cuộn danh sách lịch sử đạt 60 fps, frame p95 ≈ 16,8 ms; cả 7 test perf qua.
- Cổng kiểm tra: `go build/vet/test` qua, `svelte-check` 0 lỗi, 269 unit test, e2e 68/68 sau khi cập nhật ảnh mẫu.

**Ghi chú ảnh mẫu:** `history-dark.png` và `history-light.png` được cập nhật có chủ đích (thêm ô tìm kiếm và cột đồ thị); đã xem ảnh thực tế trước khi ghi.

**Chưa kiểm chứng:** chưa chạy trong cửa sổ Wails thật, chỉ dev-mock; `svn log --search` kiểm chứng trên repo `file://` cục bộ (svn 1.8+), chưa thử với máy chủ http/svn từ xa; đồ thị với lịch sử thật rất nhiều nhánh (>12 làn) bị cắt bên phải.

**Sửa sau review (vòng 1):**
- Lỗi bố cục tiêu đề: ô nhãn "Đồ thị" dùng `sr-only` (position: absolute) nên không chiếm ô lưới, làm lệch toàn bộ tiêu đề cột. Đã thay bằng ô trống thật (`aria-hidden`, có `title`). **Lý do:** ô lưới phải tồn tại để các cột thẳng hàng. Test e2e mới so vị trí x của từng ô tiêu đề với ô dòng. Ảnh mẫu `history-*.png` trước đó ghi lại cả lỗi (ngưỡng lệch 1% che mất), nên đã xoá và tạo lại, đã xem lại ảnh.
- Hơn 12 làn: hàm `visibleLane` dồn các làn vượt giới hạn vào cột cuối nên nút và đường không bị vẽ ra ngoài SVG (có test).
- `extendGraph` giờ so sánh toàn bộ hash đã lưu thay vì chỉ đầu/cuối; có test cho trường hợp đổi ở giữa (rebase giữ nguyên đầu và cuối).
- SVN: **`svn log -l` đếm số revision đã quét, không phải số kết quả khớp** (test mới bắt được: trang đầu chỉ có 2/3 kết quả). Đã bỏ `-l`; quét lịch sử từ mới đến cũ theo từng cửa sổ 2000 revision cho đến khi đủ `skip+limit` kết quả. **Lý do:** vẫn lọc trên máy chủ và không tải toàn bộ lịch sử khi chỉ cần trang đầu. Test `TestLogSearchPagingCountsMatches` (12 revision, cách một khớp một, cửa sổ nhỏ để chia nhiều cửa sổ) kiểm tra các trang ghép lại đúng.

### Task 3 — Stage / unstage / hủy từng khối (hunk) và từng dòng (Git)

- Trong diff của màn Thay đổi (chỉ diff "chưa stage" và "đã stage" của Git; không áp dụng cho diff commit trong Lịch sử, tệp nhị phân, tệp quá lớn, SVN): mỗi khối thay đổi có thanh tiêu đề `@@ -a,b +c,d @@`, rê chuột vào hiện nút **Stage hunk / Discard hunk…** (diff chưa stage) hoặc **Unstage hunk** (diff đã stage). Hoạt động ở cả chế độ Hai bên và Một cột.
- Lề trái có ô chọn trên mỗi dòng thay đổi: bấm để chọn, Shift+bấm chọn một đoạn, kéo để chọn nhiều dòng; dòng được chọn tô màu nhấn. Thanh "N dòng đã chọn" hiện nút **Stage dòng / Hủy dòng… / Bỏ stage dòng / Bỏ chọn**.
- Phím (khi focus trong diff): `S` stage, `U` bỏ stage, `Delete` hủy (có hộp xác nhận), `Esc` bỏ chọn, `]` / `[` chọn khối kế tiếp / trước.
- Backend: interface tùy chọn `vcs.LineStager` (`SetIndexContent`, `SetWorkingContent`) trong `internal/vcs/ext.go`, cờ `Capabilities.LineStaging` (Git `true`, SVN `false`), cài đặt ở `internal/vcs/git/index.go`; binding `App.StageLines`, `App.DiscardLines` (`internal/app/lines.go`).
- Frontend: `components/line-select.ts` (tính khối, đánh số dòng chọn, dựng nội dung mới), `components/diff-select.ts` (extension CodeMirror: lề chọn, tô dòng, tiêu đề khối), nối vào `DiffView.svelte` và `LocalChanges.svelte`; loại mutation mới `lines` ("Đang cập nhật dòng…").
- Mã lỗi mới: `content_changed` ("'{path}' đã thay đổi kể từ lúc bạn chọn dòng — hãy xem lại") và `line_staging_unsupported` (tệp xung đột, liên kết, không phải UTF-8).

**Quyết định:** frontend dựng **toàn bộ nội dung mới** của phía bị ghi (index hoặc tệp làm việc) từ hai phía diff đang hiển thị, backend chỉ ghi — không tạo patch rồi `git apply` — **Lý do:** theo brief; tránh tính toán ngữ cảnh patch dễ vỡ (CRLF, thiếu newline cuối tệp, khối sát nhau). Stage = phía cũ (index) + các thay đổi được chọn; Unstage = phía mới (index) bỏ các thay đổi được chọn (ra HEAD); Discard = tệp làm việc bỏ các thay đổi được chọn.

**Quyết định:** mọi thao tác ghi đều kèm nội dung "kỳ vọng" (đúng chuỗi diff đã hiển thị); backend đọc lại phía bị ghi **trong cùng một job của hàng đợi ghi** và từ chối với `content_changed` nếu khác — **Lý do:** an toàn dữ liệu: một view cũ không bao giờ được ghi đè nội dung index/tệp mới hơn. Index được đọc giống hệt `FileDiff` (`cat-file --filters`, có fallback blob thô) nên so sánh khớp tuyệt đối.

**Quyết định:** Stage chỉ kiểm tra index (không kiểm tra tệp làm việc) — **Lý do:** đúng giao diện brief (`expectedIndex`); nếu tệp làm việc đổi sau khi xem, index nhận đúng các dòng người dùng đã thấy và đã chọn, không mất dữ liệu nào (index không bị ghi đè vì đã kiểm tra). Discard thì ghi tệp làm việc nên kiểm tra tệp làm việc.

**Quyết định:** ghi index bằng `git hash-object -w --path=<p> --stdin` + `git update-index --add --cacheinfo <mode> <oid> <p>` — **Lý do:** `--path` áp dụng bộ lọc clean (core.autocrlf, .gitattributes): nội dung ở dạng tệp làm việc (CRLF) vào index thành LF, có test `TestSetIndexContentRespectsAutocrlf` (đọc lại từ view đã stage vẫn ở dạng CRLF nên thao tác tiếp theo không bị coi là cũ).

**Quyết định:** chế độ tệp (mode): giữ mode của mục index hiện có; nếu không có thì lấy mode trong HEAD (trường hợp bỏ stage một phần của tệp đã stage-xóa); nếu vẫn không có thì 100755 khi tệp làm việc có bit thực thi (không phải Windows), ngược lại 100644. Symlink (120000) và submodule (160000) bị từ chối — **Lý do:** stage một phần không được làm mất bit thực thi; diff của symlink hiển thị nội dung tệp đích nên ghi theo dòng sẽ sai.

**Quyết định:** tệp chưa theo dõi được stage một phần bằng `update-index --add` (tệp thành "Added" trong index, phần còn lại vẫn "chưa stage"); mục intent-to-add (`git add -N`) được thay bằng nội dung thật. Khi bỏ stage hết dòng của một tệp mà HEAD không có (nội dung index thành rỗng) thì **xóa mục khỏi index** (`update-index --force-remove`) thay vì để một tệp rỗng ở trạng thái Added — **Lý do:** giống `git reset -p` với tệp mới; tệp làm việc không bị đụng tới (có test). Hệ quả phụ: stage "xóa mọi dòng" của một tệp mới đã stage (không có trong HEAD) cũng đưa nó về chưa theo dõi thay vì "tệp rỗng đã stage" — không mất dữ liệu, ghi nhận như giới hạn nhỏ.

**Quyết định:** hủy dòng ghi tệp làm việc qua tệp tạm cùng thư mục (`.<tên>.sourcehub-*`), đặt lại quyền gốc rồi `rename` đè lên; kiểm tra nội dung **hai lần** (trước khi ghi tệp tạm và ngay trước rename) — **Lý do:** không bao giờ để lại tệp ghi dở; thu hẹp khoảng hở với trình soạn thảo bên ngoài (không thể đóng hoàn toàn — cùng giới hạn với `DiscardChecked`). Tệp đang bị xóa trong thư mục làm việc (kỳ vọng "") được tạo lại với mode của index.

**Quyết định:** từ chối (`line_staging_unsupported`) khi nội dung hiện tại không phải UTF-8 hợp lệ — **Lý do:** Wails chuyển chuỗi qua JSON, byte không hợp lệ thành U+FFFD; nội dung dựng lại sẽ hỏng mã hóa. Kiểm tra này cho thông báo rõ ràng thay vì `content_changed` khó hiểu. Tệp xung đột (có stage 1–3) cũng bị từ chối; giao diện không bật chọn dòng cho tệp `conflicted`/`typechange`.

**Quyết định:** khối được tính bằng chính `lineRegions` của `line-diff.ts` trên các dòng đã chuẩn hóa EOL (giống hệt cái DiffView hiển thị), còn nội dung dựng lại từ **dòng thô** (giữ nguyên `\r\n`/`\n` của từng dòng) — **Lý do:** số dòng trong editor khớp 1:1 với dòng trong khối; CRLF được giữ chính xác. Dòng không đổi lấy từ phía đang bị ghi (index khi stage, phía mới khi unstage/hủy) nên khác biệt chỉ-EOL (vô hình trong view) không bao giờ bị áp dụng ngầm. Dòng cuối không có newline mà không còn đứng cuối sẽ được thêm kiểu xuống dòng của tệp.

**Quyết định:** chỉ cho chọn dòng khi diff hiển thị là diff chính xác (không phải "diff đơn giản hóa"), văn bản không chứa `\r` đơn lẻ, và việc tính khối xong trong 200 ms — **Lý do:** CodeMirror coi `\r` đơn là xuống dòng còn bộ tách dòng thô thì không, số dòng sẽ lệch; diff thô (coarse) không có khối thật; giới hạn thời gian giữ UI không bị treo với tệp gần 2 MB (khi đó chỉ không hiện tính năng chọn dòng).

**Quyết định:** dòng bị xóa trong chế độ Một cột được xác định qua **tài liệu gốc** (`chunk.fromA` + vị trí hàng trong widget xóa), không dựa vào cách CodeMirror gom chunk — **Lý do:** CodeMirror có thể gộp hai khối cách nhau một dòng trống; ánh xạ theo số dòng gốc bảo đảm không bao giờ chọn nhầm dòng (tệ nhất là một hàng không chọn được).

**Quyết định:** nút trên tiêu đề khối có `tabindex=-1`; người dùng bàn phím dùng `]` / `[` để chọn cả khối rồi `S` / `U` / `Delete` (khai báo qua `aria-keyshortcuts` trên vùng nội dung diff) — **Lý do:** mỗi khối 1–2 điểm Tab sẽ chôn phần còn lại của cửa sổ sau hàng chục điểm dừng (test a11y "thứ tự Tab, không bẫy" bắt được lỗi này). Chọn từng dòng riêng lẻ bằng bàn phím chưa hỗ trợ.

**Quyết định:** danh sách thao tác (`actions`) truyền vào DiffView giữ cố định theo tệp; trạng thái tạm (đang bận, "hủy" bị tắt khi trạng thái repo chưa chắc chắn) truyền riêng (`busy`, `disabled`) và chỉ đổi CSS/nút — **Lý do:** `statusUnsure` bật/tắt mỗi lần làm mới; nếu nằm trong `actions` thì editor bị dựng lại liên tục (mất vị trí cuộn, mất lựa chọn).

**Quyết định:** lựa chọn dòng bị xóa khi đối tượng diff đổi (tệp khác hoặc nội dung đổi sau khi làm mới); giữ nguyên khi chỉ đổi chế độ hiển thị — **Lý do:** id dòng chọn chỉ có nghĩa với đúng hai phía diff đã dùng để tính khối.

**Quyết định:** hủy khối cũng hỏi xác nhận như hủy dòng — **Lý do:** đều ghi đè tệp làm việc, không hoàn tác được.

**Kết quả kiểm tra:**
- Go (RED trước — biên dịch lỗi vì chưa có `SetIndexContent`/`LineStager`, rồi GREEN): `TestSetIndexContentStagesPartial`, `TestSetIndexContentRejectsStale`, `TestSetIndexContentRespectsAutocrlf`, `TestSetIndexContentNewFile`, `TestSetIndexContentIntentToAdd`, `TestSetIndexContentKeepsExecutableMode`, `TestSetIndexContentStagedDeletionTakesHeadMode` (RED: mode 100644 → sửa → GREEN), `TestSetIndexContentRefusesConflict`, `TestSetWorkingContentDiscardsLines`, `TestSetWorkingContentRejectsStale`, `TestSetWorkingContentKeepsMode` (bỏ qua trên Windows), `TestSetWorkingContentRestoresDeletedFile`, `TestLineStagingRefusesNonUTF8`, `TestLineStagingRejectsBadPath`; app: `TestLineStagingUnsupported`, `TestLineStagingCallsRepoAndEmitsChanged`; SVN báo `LineStaging=false`.
- Vitest `line-select.test.ts` (22 test): stage một khối trong hai, stage một dòng thêm, stage một dòng xóa, unstage đảo ngược, hủy, các trường hợp thiếu newline cuối, CRLF, khác biệt chỉ-EOL, `\r` đơn lẻ, giới hạn ngân sách, và 400 cặp ngẫu nhiên có seed (chọn tất cả/không gì/phần bù).
- E2E mới `e2e/lines.spec.ts` (7 test): stage khối (kiểm tra đúng nội dung gửi đi), chọn bằng lề + Shift + `S` + `Esc`, bàn phím `]` + `S`, hủy dòng có xác nhận và báo `content_changed`, diff đã stage chỉ có Unstage, chế độ Một cột chọn dòng bị xóa, SVN không có tính năng.
- Cổng kiểm tra: `go build/vet/test ./...` qua; `svelte-check` 0 lỗi; 290 unit test; e2e 76/76 (không tính perf).

**Ghi chú ảnh mẫu:** `changes-diff-dark.png` và `changes-diff-light.png` cập nhật có chủ đích (thêm tiêu đề khối và cột ô chọn); đã xem ảnh thực tế trước khi cập nhật.

**Chưa kiểm chứng:** chưa chạy trong cửa sổ Wails thật (chỉ dev-mock + test Go với git thật); bảo toàn mode khi hủy dòng chỉ được test trên Unix (bỏ qua trên Windows); tệp làm việc chỉ-đọc trên Windows (rename đè có thể bị từ chối — sẽ báo lỗi, không mất dữ liệu); `.gitattributes` có `working-tree-encoding` (UTF-16…) chưa thử.

**Sửa sau review (vòng 1) — Task 3:**
- **Văn bản không phải UTF-8 (nghiêm trọng):** trước đây chỉ kiểm tra phía bị ghi, nên dòng sao chép từ phía kia (tệp làm việc Latin-1 khi stage, dòng HEAD khi unstage, dòng index khi hủy) qua JSON thành U+FFFD và bị ghi hỏng âm thầm. **Quyết định:** `FileDiff` có thêm cờ `notUtf8` (giao diện tắt chọn dòng) **và** backend kiểm tra cả phía nguồn: `SetIndexContent` kiểm tra index, HEAD và tệp làm việc; `SetWorkingContent` kiểm tra tệp làm việc và index; sai thì `line_staging_unsupported` — **Lý do:** phòng thủ hai lớp; backend không biết stage hay unstage nên kiểm tra mọi phía có thể là nguồn. Giới hạn: unstage của tệp đổi tên dùng HEAD ở đường dẫn cũ, chỉ được chặn bởi cờ `notUtf8` ở giao diện.
- **CRLF đã có trong index với core.autocrlf / text=auto:** `hash-object --path` đổi cả tệp sang LF, khác `git add` (giữ CRLF khi blob trong index đã có CRLF). **Quyết định:** tái hiện quy tắc của git: khi blob hiện tại có CRLF và chuyển đổi EOL là "auto" (`text=auto`, hoặc `text`/`eol` không đặt và `core.autocrlf` true/input) thì băm bằng `--no-filters` (nội dung lưu đúng như hiển thị, vì khi đó git cũng không chuyển đổi lúc checkout). Có thuộc tính `filter`, `ident` hoặc `working-tree-encoding` thì vẫn dùng đường lọc thường — **Lý do:** không phá các bộ lọc khác; trường hợp kết hợp này hiếm.
- **Stage toàn bộ một tệp đã xóa** trước đây ghi tệp rỗng. **Quyết định:** nội dung rỗng + tệp làm việc không còn → `update-index --force-remove` (stage việc xóa, như "Stage deletion?" của `git add -p`).
- **Hủy dòng tạo lại symlink/submodule thành tệp thường:** `SetWorkingContent` giờ đọc mục index trước và từ chối mode 120000/160000 và tệp xung đột; `FileDiff` có cờ `notRegular` (symlink/submodule ở bất kỳ phía nào, kể cả tệp làm việc là symlink) để giao diện ẩn chọn dòng. `headEntry` cũng nhận submodule trong HEAD để không bao giờ tạo mục 100644 thay cho nó.
- **Ghi xuyên qua thư mục liên kết (junction/symlink):** kiểm tra `fsx.HasLinkParent` trước khi tạo thư mục/tệp tạm và lặp lại ngay trước `rename`; lỗi `discard_link` (dùng lại thông báo sẵn có) — **Lý do:** giống cơ chế bảo vệ của Hủy tệp chưa theo dõi.
- **Lệnh trong registry:** `diff.stageSelection` (S), `diff.unstageSelection` (U), `diff.discardSelection` (Delete), `diff.nextHunk` (]), `diff.prevHunk` ([) nằm trong menu Repository và hộp Phím tắt, bật chỉ khi diff Thay đổi của repo đang mở có lựa chọn và repo rảnh (không có thao tác mạng, không có mutation). **Quyết định:** thêm thuộc tính `scope: 'diff'` cho lệnh: trình xử lý phím toàn cục bỏ qua lệnh có scope, DiffView gọi `handleScopedShortcut` — **Lý do:** phím đơn S/U/Delete không được đụng tới ô commit hay danh sách tệp; menu vẫn chạy được (lựa chọn được DiffView công bố vào `line-selection.svelte.ts` theo repo). Esc (bỏ chọn) vẫn là phím cục bộ, không phải lệnh.
- Phụ: tệp mới mà đường dẫn là thư mục/không phải tệp thường bị từ chối; thêm test đường dẫn có thư mục con, dấu cách và tiếng Việt.
- **Kiểm tra:** Go mới `TestLineStagingRefusesNonUTF8SourceSide` (4 trường hợp), `TestFileDiffFlagsNotUTF8AndNotRegular`, `TestSetIndexContentKeepsCRLFAlreadyInIndex`, `TestSetIndexContentStagesWholeDeletion`, `TestSetWorkingContentRefusesLinkAndGitlinkEntries`, `TestSetWorkingContentRefusesJunctionParent` (Windows), `TestSetIndexContentRefusesDirectory`, `TestLineStagingUnicodeSubdirPath` — tất cả RED trước khi sửa (trừ test đường dẫn Unicode vốn đã qua). Vitest `commands-lines.test.ts` (4, viết cùng lúc với phần sửa); e2e thêm 3 test (menu, phím S ngoài diff không làm gì, không chọn được khi không phải UTF-8). Cổng: `go build/vet/test` qua, `svelte-check` 0 lỗi, 294 unit test, e2e 79/79.

### Task 4 — Stash (Git)

**Đã xây dựng:**
- Backend: interface tùy chọn `vcs.Stasher` (`internal/vcs/ext.go`) + `internal/vcs/git/stash.go` (`StashList/Save/Apply/Drop/Files`); `internal/app/stash.go` (binding `StashList/Save/Apply/Drop/Files`, dùng capability `Stash` có sẵn). `FileDiff` với `Commit: "stash@{n}"` hiển thị đúng tệp untracked (từ `^3`).
- Giao diện: mục "Stashes" trong sidebar (menu chuột phải/Shift+F10: Áp dụng, Pop, Xoá; chuột phải tiêu đề mục: Stash thay đổi…), hộp thoại Stash (mô tả, gồm untracked, giữ index), màn hình chi tiết stash (đầu trang + nút Apply/Pop/Drop, danh sách tệp, diff — dùng lại `CommitDetail`), lệnh `repo.stash` / `repo.stashPop` trong menu Repository. Mọi chuỗi có vi + en.

**Quyết định:** `StashApply` và `StashDrop` nhận thêm tham số `hash` (ngoài `ref`) và kiểm tra `ref` còn trỏ đúng `hash` ngay trong job của hàng đợi ghi; sai → mã `stash_changed` — **Lý do:** `stash@{n}` dịch chỗ sau mỗi lần drop/pop; giao diện cũ không được phép xoá/áp dụng nhầm stash khác (test `TestStashStaleRefRefusedByHash`).
**Quyết định:** dùng mã lỗi riêng `stash_changed` thay vì `content_changed` — **Lý do:** thông báo của `content_changed` nói về "dòng đã chọn của tệp", sai ngữ cảnh.
**Quyết định:** `vcs.Stash` có thêm trường `Hash` (ngoài Ref/Index/Message/Branch/Time) — **Lý do:** cần định danh ổn định cho quyết định trên và để giữ lựa chọn khi danh sách tải lại.
**Quyết định:** pop bị xung đột trả `stash_conflict`, git giữ stash; giao diện báo rõ "stash vẫn được giữ lại" — **Lý do:** tránh người dùng tưởng đã mất stash; lỗi "would be overwritten" được đổi sang `checkout_would_overwrite` có sẵn.
**Quyết định:** stash không có gì để lưu → `stash_nothing` (git thoát mã 0 và chỉ in thông báo), repo chưa có commit → `stash_no_commits` kiểm tra trước khi gọi git — **Lý do:** báo lỗi rõ ràng, không im lặng "thành công".
**Quyết định:** xoá stash luôn hỏi xác nhận, nêu tên (mô tả) stash, nút nguy hiểm; Apply/Pop không hỏi — **Lý do:** drop là thao tác mất dữ liệu; apply/pop khôi phục được hoặc giữ stash khi lỗi.
**Quyết định:** đồ thị History vẫn không chứa stash (không đổi `HEAD --branches --tags --remotes`) — **Lý do:** theo thiết kế Task 2; stash chỉ ở sidebar.
**Quyết định:** thêm kiểu khoá thay đổi `stash` vào `MutationGate` và view `stash` (không có mục trong nav; vào bằng cách chọn stash ở sidebar); sau khi pop/drop stash đang xem thì quay về "Thay đổi cục bộ" — **Lý do:** các thao tác stash không chồng với stage/commit; không để màn hình trỏ tới stash đã mất.
**Quyết định:** thao tác stash phát `repo:changed` với `refs: true` — **Lý do:** stash là ref (`refs/stash`) nên danh sách sidebar tải lại qua cơ chế sẵn có.

**Kết quả kiểm tra:**
- Go (`internal/vcs/git/stash_test.go`): `TestStashSaveListApplyDrop`, `TestStashIncludeUntracked`, `TestStashPopConflictKeepsStash`, `TestStashOnNoCommitsReportsError`, `TestStashFilesIncludesUntracked` (gồm diff tệp tracked/untracked), cộng `TestStashDefaultMessageWIP`, `TestStashNothingToSave`, `TestStashKeepIndex`, `TestStashStaleRefRefusedByHash`. Lỗi duy nhất gặp lúc viết: diff tệp untracked của stash (đã sửa `sideSize` cho phía "không tồn tại" đặt sẵn).
- E2E mới `e2e/stash.spec.ts` (5 test): lưu stash có mô tả + untracked, hiện trong sidebar; chọn stash xem tệp/diff rồi pop; drop có hỏi xác nhận (Cancel giữ nguyên); pop xung đột giữ stash và báo; SVN không có mục Stashes.
- Cổng kiểm tra: `go build/vet/test ./...` qua; `svelte-check` 0 lỗi; 294 unit test; e2e 84/84 (không tính perf). Ảnh mẫu thị giác không đổi (vẫn qua với mục Stashes mới trong sidebar, nằm trong ngưỡng so sánh).

**Chưa kiểm chứng:** chưa chạy trong cửa sổ Wails thật (chỉ dev-mock + test Go với git thật); chưa có test vitest riêng cho `stash.svelte.ts` (logic được phủ bởi e2e).

**Sửa sau review (vòng 1) — Task 4:**
- **Danh sách cũ không tự tải lại sau `stash_changed`:** backend chỉ phát `repo:changed` khi thành công. **Quyết định:** khi apply/pop/drop trả `stash_changed`, giao diện tăng `ui.refsVersion` để sidebar tải lại danh sách — **Lý do:** nếu không người dùng cứ gặp "danh sách đã thay đổi" mãi. Có e2e (`?stashstale`).
- **"would be overwritten" bị báo nhầm là `checkout_would_overwrite`:** **Quyết định:** mã riêng `stash_dirty` ("Thay đổi cục bộ sẽ bị stash ghi đè — hãy commit hoặc hủy chúng trước", stash được giữ) — **Lý do:** thông báo cũ bảo "hãy stash" là vòng lặp vô nghĩa. Test git thật `TestStashApplyDirtyFileReportsStashDirty`.
- Phụ: so khớp stderr của git không phân biệt hoa thường; sửa chú thích `ext.go` (`stash_changed`); `TestStashKeepIndex` kiểm tra stash đã được tạo; dọn dòng thừa trong test.
- **Kiểm tra:** Go stash tests qua; build/vet/test qua; svelte-check 0 lỗi; 294 unit test; e2e 85/85 (không tính perf). Không làm mục tùy chọn (diff theo hash commit của stash).

### Task 5 — Merge, rebase, cherry-pick, revert, reset và trạng thái thao tác (Git)

**Đã xây dựng:**
- `vcs.Status` có thêm `Operation` (`""|merge|rebase|cherry-pick|revert`) và `OperationStep` (vd. `"3/7"` khi rebase). Interface tùy chọn `vcs.HistoryEditor` + `vcs.MergeOptions{NoFF, Squash}` (`internal/vcs/ext.go`); Git cài đặt trong `internal/vcs/git/history_edit.go` (`Merge`, `Rebase`, `CherryPick`, `Revert`, `Reset`, `ContinueOp`, `SkipOp`, `AbortOp`); binding App trong `internal/app/history_edit.go` (cùng tên, `id` đứng đầu, phát `repo:changed{refs:true}`).
- Watcher: thư mục `rebase-merge/` và `rebase-apply/` xuất hiện/biến mất (và bộ đếm bước `msgnum`/`next` bên trong) giờ cũng làm mới trạng thái; `MERGE_HEAD`/`CHERRY_PICK_HEAD`/`REVERT_HEAD` vốn đã được theo dõi.
- Giao diện: dải `OperationBanner` phía trên vùng làm việc ("Đang merge… / Đang rebase · bước 3/7", số tệp còn xung đột, Tiếp tục / Bỏ qua / Hủy; Tiếp tục tắt cho tới khi hết xung đột); menu chuột phải nhánh ở sidebar: "Merge … vào <nhánh hiện tại>…" (hộp thoại chọn mặc định / --no-ff / --squash) và "Rebase <nhánh hiện tại> lên …" (hỏi xác nhận); menu chuột phải (và Shift+F10 / phím Menu) cho dòng commit trong History: Cherry-pick, Revert…, Reset <nhánh> về đây… (hộp thoại soft/mixed/hard; hard hỏi thêm một lần, nút nguy hiểm, nêu tên nhánh + commit đích và cảnh báo mất thay đổi chưa commit), Tạo nhánh/tag tại đây… (dùng lại BranchDialog của Task 1), Sao chép mã commit. Lệnh `repo.continueOp` / `repo.skipOp` / `repo.abortOp` trong menu Repository. Ô commit chuyển sang luồng thao tác. Mọi chuỗi có vi + en; mã lỗi mới có thông báo vi + en.

**Quyết định:** một cờ capability `HistoryEdit` (thay vì `Merge`/`CherryPick`/`Reset` riêng); `Rebase` cũ vẫn chỉ dùng cho chế độ pull — **Lý do:** cả nhóm thao tác đi cùng nhau trong một interface; SVN báo `false` (merge SVN sẽ có API riêng ở task sau).
**Quyết định:** phát hiện thao tác bằng **một** lệnh `git rev-parse --git-path rebase-merge --git-path rebase-apply --git-path MERGE_HEAD --git-path CHERRY_PICK_HEAD --git-path REVERT_HEAD --git-path sequencer`, lưu cache theo Repo; mỗi lần `Status` chỉ `stat` vài tệp — **Lý do:** status chạy rất thường xuyên (mỗi lần watcher báo); `--git-path` trả đúng thư mục git riêng của worktree.
**Quyết định:** `rebase-apply` có tệp `applying` (đó là `git am`) không tính là rebase; `sequencer/todo` còn lệnh (cherry-pick/revert nhiều commit mà commit đang dừng đã được commit tay) vẫn báo `cherry-pick`/`revert` — **Lý do:** khớp cách `git status` báo; nếu không người dùng bị kẹt với sequencer mà giao diện không cho Tiếp tục/Hủy.
**Quyết định:** dùng `GIT_EDITOR=:` (cùng `GIT_SEQUENCE_EDITOR=:` và `GIT_MERGE_AUTOEDIT=no`) thay cho `GIT_EDITOR=true` như brief gợi ý — **Lý do:** `:` là "editor rỗng" mà git tự nhận diện và bỏ qua hoàn toàn (không cần tìm `true.exe` trong PATH — trên Windows khi git chạy trực tiếp từ `mingw64/bin`, `usr/bin` có thể không nằm trong PATH). Kết quả như nhau: giữ nội dung mặc định, không bao giờ mở editor. Thêm `merge --no-edit` / `revert --no-edit`.
**Quyết định:** dừng vì xung đột trả `nil` (không phải lỗi): sau khi git thất bại, nếu thao tác đang dở (hoặc đầu ra có "CONFLICT", trường hợp `--squash` không để lại MERGE_HEAD) thì coi là dừng — **Lý do:** theo brief; giao diện đọc `Operation` + tệp xung đột từ status.
**Quyết định:** "would be overwritten" (cả tệp chưa theo dõi) khi merge/cherry-pick/revert → `merge_would_overwrite`; rebase với cây bẩn ("cannot rebase: You have unstaged changes / Your index contains uncommitted changes") → `rebase_dirty` — **Lý do:** cherry-pick/revert cũng là merge nội bộ; thông báo "thay đổi chưa commit sẽ bị ghi đè — hãy commit hoặc stash trước" đúng cho cả ba, không cần thêm mã.
**Quyết định:** cherry-pick/revert commit merge bị từ chối với `merge_commit_needs_parent` (không làm bộ chọn cha `-m`) — **Lý do:** giữ phạm vi; thông báo chỉ cách làm bằng dòng lệnh. Mục menu vẫn bật để người dùng thấy lý do (menu ngữ cảnh không có tooltip giải thích trạng thái tắt).
**Quyết định:** khi đang có thao tác dở, backend từ chối merge/rebase/cherry-pick/revert/reset mới với `operation_in_progress` (kiểm tra trước khi gọi git) — **Lý do:** git sẽ thất bại và để lại trạng thái cũ, mà quy tắc "đang dở = dừng vì xung đột" ở trên sẽ báo nhầm thành công; reset hard giữa rebase cũng để lại `rebase-merge` rác.
**Quyết định:** `ContinueOp` kiểm tra trước số tệp xung đột (`conflicts_remaining` kèm số lượng); không có thao tác → `nothing_to_continue` / `nothing_to_skip` / `nothing_to_abort`; Skip với merge → `cannot_skip_merge`; continue mà commit thành rỗng (thay đổi đã có sẵn) → `op_empty_commit` (gợi ý Bỏ qua) — **Lý do:** thông báo rõ thay vì lỗi thô của git. Continue dừng lại ở commit sau do xung đột mới → `nil`.
**Quyết định:** rebase trên HEAD tách rời được cho phép (git hỗ trợ), nhánh khác không bị di chuyển — **Lý do:** `TestRebaseOnDetachedHead` xác nhận hành vi đúng của git; không có lý do chặn.
**Quyết định:** dải thông báo đặt trong `RepoView` (ngay dưới thanh tiến trình, trên vùng làm việc) chứ không chỉ trên Local Changes — **Lý do:** sau khi rebase/cherry-pick từ History, người dùng vẫn thấy ngay trạng thái và nút Tiếp tục/Hủy ở mọi màn hình.
**Quyết định:** ô commit khi có thao tác dở: merge/cherry-pick/revert — để trống thì nút là "Tiếp tục <thao tác>" (giữ nội dung mặc định của git), gõ nội dung thì nút là "Commit <thao tác>" (commit kết thúc bước đó với nội dung của bạn, cho phép kể cả khi không có gì staged, vẫn tắt khi còn xung đột); rebase — chỉ có "Tiếp tục rebase", ô nhập bị tắt với gợi ý; tùy chọn Amend ẩn — **Lý do:** rebase giữ nội dung riêng của từng commit; amend giữa thao tác dễ gây nhầm.
**Quyết định:** khi đang có thao tác dở, giao diện tắt/từ chối pull (nút + lệnh + `startOp`), stash (lưu, apply/pop), checkout nhánh, merge/rebase/cherry-pick/revert/reset (mục menu tắt, gọi trực tiếp thì báo "Đang có … dở dang"); Tiếp tục/Bỏ qua/Hủy và commit vẫn dùng được — **Lý do:** theo yêu cầu; một hàm chung `refuseDuringOperation` trong `state.svelte.ts` để mọi lối vào (menu, phím tắt, sidebar, double-click) đều qua cùng một chốt.
**Quyết định:** Hủy (abort), Bỏ qua (skip), Reset hard và Revert hỏi xác nhận (abort/skip/reset hard là nút nguy hiểm); Rebase hỏi xác nhận thường (nhắc cần force push nếu đã push); Cherry-pick và Merge không hỏi thêm (merge đã có hộp thoại chọn cách merge) — **Lý do:** chỉ chặn những thao tác mất dữ liệu hoặc viết lại lịch sử.
**Quyết định:** thêm kiểu khoá thay đổi `history` vào `MutationGate` — **Lý do:** các thao tác này không chồng lên stage/commit/stash; banner và lệnh tắt khi có mutation hoặc thao tác mạng đang chạy.
**Quyết định:** tách `copyText` (clipboard Wails, dự phòng clipboard trình duyệt) ra `lib/clipboard.ts` để menu History dùng lại — **Lý do:** tránh nhập vòng `commands.ts` ↔ `history-edit.svelte.ts`.
**Quyết định:** watcher coi việc tạo/xoá `rebase-merge`/`rebase-apply` là thay đổi refs và theo dõi bên trong chúng chỉ tệp bộ đếm bước — **Lý do:** trước đây thư mục ở cấp trên của `.git` bị bỏ qua nên bắt đầu rebase (không đổi HEAD nếu dừng ngay ở commit đầu) có thể không làm mới; các tệp khác trong đó là nhiễu.

**Kết quả kiểm tra:**
- Go `internal/vcs/git/history_edit_test.go` (repo git thật): `TestMergeFastForward`, `TestMergeConflictSetsOperation`, `TestStatusReportsOperation` (merge, cherry-pick, revert, rebase 1/2, sau abort), `TestAbortMerge`, `TestRebaseConflictContinue`, `TestCherryPickAndRevert`, `TestResetModes`, `TestContinueWithoutOperation`, `TestRebaseOnDetachedHead`, cộng `TestHistoryEditCapability`, `TestMergeNoFFAndSquash`, `TestMergeContinueKeepsDefaultMessage`, `TestMergeWouldOverwrite`, `TestMergeUnknownRef`, `TestRebaseSkip`, `TestRebaseDirty`, `TestCherryPickConflictAndAbort`, `TestCherryPickMergeCommitRefused`, `TestOperationInProgressRefusesNewOne`, `TestCherryPickEmptyThenContinue`, `TestRebaseContinueStopsAgain`. App: `TestHistoryEditUnsupported`, `TestHistoryEditCallsRepoAndEmitsRefsChanged`. Watch: `TestClassifyOperationState` (RED trước khi sửa watcher).
- Vitest `src/lib/operation.test.ts` (7 test: trạng thái banner, đếm xung đột, chế độ ô commit). E2E mới `e2e/history-edit.spec.ts` (4 test, dev-mock): merge xung đột → banner đếm 2 tệp, Tiếp tục tắt, Pull tắt, stage từng tệp → Tiếp tục; Hủy hỏi xác nhận; rebase hiện bước 1/3; menu dòng commit (cherry-pick, commit merge bị từ chối với thông báo rõ, reset hard qua Shift+F10 với xác nhận nêu nhánh + commit). Dev-mock có `?mergeconflict`.
- Cổng: `go build/vet/test ./...` qua; `svelte-check` 0 lỗi; 301 unit test (vitest); e2e 89/89 (không tính perf). Ảnh mẫu thị giác không đổi (không cần cập nhật).

**Chưa kiểm chứng:** chưa chạy trong cửa sổ Wails thật (chỉ dev-mock + test Go với git thật); trình soạn thảo xung đột 3 phía là Task 6 (hiện dòng xung đột chỉ có các thao tác sẵn có: stage = đánh dấu đã giải quyết, hủy…); `git am` (rebase-apply có `applying`) cố ý không hiển thị; merge/rebase chạy đồng bộ trong giới hạn 5 phút của thao tác ghi, không có thanh tiến trình/hủy.

### Task 6 — Trình gộp xung đột ba chiều (Git + SVN)

**Đã xây dựng:**
- Interface tùy chọn `vcs.ConflictResolver` + kiểu `vcs.ConflictSides` (`internal/vcs/ext.go`), cờ capability `Conflicts3` (Git và SVN đều `true`). Git: `internal/vcs/git/conflict.go` (`ConflictSides` đọc stage `:1/:2/:3` + tệp làm việc, `ResolveContent` ghi tệp rồi `git add`, `ResolveSide` = `git checkout --ours/--theirs` + `git add`, hoặc `git rm` khi phía đó đã xóa tệp). SVN: `internal/vcs/svn/conflict.go` (đọc `prev-base-file` / `prev-wc-file` / `cur-base-file` từ `svn info --xml`, `ResolveContent` ghi tệp rồi `svn resolve --accept working`, `ResolveSide` = `mine-full`/`theirs-full`). Binding App: `ConflictSides`, `ResolveConflict`, `ResolveConflictSide` (`internal/app/conflict.go`).
- Hàm ghi an toàn dùng chung `fsx.ReplaceText` (`internal/fsx/replace.go`): chỉ ghi khi nội dung trên đĩa đúng bằng nội dung UI đã thấy, ghi qua tệp tạm cùng thư mục rồi rename, giữ quyền tệp, từ chối thư mục cha là symlink/junction, từ chối tệp không phải UTF-8 / không phải tệp thường, kiểm tra lại ngay trước rename. `SetWorkingContent` của Task 3 được chuyển sang dùng hàm này (bỏ code trùng). Thêm `fsx.FileHash` (SHA-256).
- Frontend: `views/merge3.ts` (diff3 theo dòng, dùng lại Myers `lineRegions` của Task 3), `views/merge-cm.ts` (CodeMirror: hai khung chỉ đọc + khung kết quả sửa được, theo dõi vị trí từng đoạn xung đột qua mọi lần sửa), `views/MergeEditor.svelte` (một view trong RepoView như changes/history), `merge-editor.svelte.ts` (tệp đang mở, mở/đóng, chuyển sang tệp kế tiếp), `merge-targets.svelte.ts` (F7/Shift+F7 cho registry lệnh).
- Lối vào: double-click / Enter trên dòng xung đột ở Local Changes (+ mục menu chuột phải "Mở trình gộp xung đột…"), nút "Giải quyết…" trên dải thao tác, lệnh `conflict.open` ("Giải quyết xung đột…" trong menu Repository) và `merge.nextConflict` (F7) / `merge.prevConflict` (Shift+F7).
- Trong trình gộp: đầu trang có tên tệp, danh sách tệp còn xung đột (chọn để chuyển), "Dùng tệp ours / theirs", Tải lại, "Lưu & đánh dấu đã giải quyết"; thanh xung đột hiện "Xung đột i/n · còn k chưa giải quyết", trước/sau, "Lấy ours / Lấy theirs / Cả hai (ours trước) / Cả hai (theirs trước)". Tệp nhị phân / không UTF-8 / liên kết / quá lớn và xung đột sửa–xóa hiện bảng chọn nguyên tệp (giữ bản X / xóa tệp). Xung đột cấu trúc SVN hiện hướng dẫn "giải quyết trong terminal" + "Giữ bản của tôi" / "Nhận bản từ repository" + nút Mở terminal; xung đột thuộc tính SVN hiện hướng dẫn + Mở terminal.
- Sửa các việc còn lại của Task 5: (a) `merge --squash` dừng vì xung đột giờ trả `squash_conflicts{count}` (trước đây báo thành công, không có banner) — App vẫn phát `repo:changed`, giao diện hiện thông báo "Squash merge dừng lại — N tệp xung đột"; (b) ô commit tắt nút Commit khi cherry-pick/revert mà chưa stage gì, kèm dòng "Chưa stage gì — dùng Bỏ qua"; (c) Skip ở trạng thái chỉ còn sequencer trả `nothing_to_skip` (vi+en) thay cho lỗi thô "there is nothing to skip".

**Quyết định:** thêm phương thức thứ ba `ResolveSide(path, side, expectedHash)` ngoài hai phương thức trong brief — **Lý do:** brief yêu cầu "Dùng tệp ours/theirs" cho cả tệp nhị phân, mà nội dung nhị phân không được đi qua JSON; git/svn tự chép phía đó (`checkout --ours/--theirs`, `--accept mine-full/theirs-full`).
**Quyết định:** `ConflictSides` trả `WorkingHash` (SHA-256 của tệp trên đĩa) và `ResolveSide` từ chối khi hash khác — **Lý do:** chọn nguyên tệp cũng ghi đè tệp làm việc; nếu tệp bị sửa ở nơi khác sau khi mở trình gộp thì không được âm thầm ghi đè (giống kiểm tra `expectedWorking` của `ResolveContent`).
**Quyết định:** thêm các trường `HasBase/HasOurs/HasTheirs/HasWorking` và `Operation` vào `ConflictSides` — **Lý do:** phân biệt add/add (không có base), sửa/xóa (thiếu một phía) và đặt tên đúng vai trò từng phía theo thao tác.
**Quyết định:** backend chỉ trả tên tham chiếu trong `OursLabel/TheirsLabel` (vd. `HEAD (main)` / `feature` khi merge; tên nhánh upstream / `abc1234 <tiêu đề>` khi rebase; `r2` / `r3` khi svn update), còn từ chỉ vai trò ("Hiện tại (ours)", "Upstream (ours)", "Commit của bạn (theirs)", "Của bạn (ours)", "Từ repository (theirs)"…) do frontend dịch theo `Operation` — **Lý do:** chuỗi do backend sinh ra không dịch được vi/en; khi rebase "ours" là upstream và "theirs" là commit của bạn, nên nhãn vai trò phải đổi theo thao tác.
**Quyết định:** tên phía theirs khi merge lấy từ dòng đầu của `MERGE_MSG` ("Merge branch 'x'…"), không có thì dùng mã ngắn + tiêu đề của `MERGE_HEAD`; tên upstream khi rebase dùng `git name-rev --refs=refs/heads/* --refs=refs/remotes/*` của `onto`, nếu kết quả có `~`/`^` thì dùng mã ngắn — **Lý do:** cho đúng tên nhánh người dùng đã chọn, không bao giờ hiện tên sai.
**Quyết định:** mã lỗi riêng `conflict_file_changed` và `conflict_link` thay vì dùng lại `content_changed` / `discard_link` — **Lý do:** thông báo cũ nói về "chọn dòng" và "hủy", sai ngữ cảnh trong trình gộp.
**Quyết định:** `ResolveContent` từ chối (`conflict_not_text`) khi bất kỳ stage nào là nhị phân / không UTF-8 / symlink / submodule hay nội dung có byte NUL — **Lý do:** an toàn dữ liệu: những tệp này chỉ được giải quyết bằng chọn nguyên tệp; không để một client gửi nhầm văn bản đã bị biến đổi.
**Quyết định:** Git: kiểm tra thư mục cha là liên kết cũng áp dụng cho `ResolveSide` trước khi gọi git; hàm `refuseLinkParent` cũ (chỉ còn dùng ở chỗ đã chuyển sang `fsx`) được xóa — **Lý do:** tránh code chết; một chỗ kiểm tra duy nhất.
**Quyết định:** SVN: xung đột cấu trúc — "Giữ bản của tôi" dùng `svn resolve --accept working`, "Nhận bản từ repository" thử `--accept theirs-full`; nếu svn từ chối (W195024 "Inapplicable conflict resolution option") thì trả `resolve_option_inapplicable` với hướng dẫn dùng terminal — **Lý do:** đã chạy thử trên svn 1.14.2 cài sẵn: với xung đột "sửa cục bộ / xóa từ repository", cả `mine-full` lẫn `theirs-full` đều bị svn từ chối; chỉ `working` được chấp nhận. Brief ghi mine-full/theirs-full nhưng như vậy nút "giữ của tôi" sẽ luôn hỏng. Xung đột cấu trúc bỏ qua kiểm tra hash (không có nội dung văn bản để so; có hộp xác nhận).
**Quyết định (sửa sau review vòng 1):** SVN: một tệp vừa xung đột nội dung vừa xung đột thuộc tính/cấu trúc thì `ConflictSides`, `ResolveContent` và `ResolveSide` đều từ chối với `property_conflict` / `tree_conflict` (tham số `mixed`), giao diện hiện hướng dẫn giải quyết trong terminal và ẩn nút Giữ/Nhận; `ResolveSide` cũng từ chối mọi xung đột thuộc tính — **Lý do:** `svn resolve --accept working/mine-full/theirs-full` (svn 1.14 không có lựa chọn chỉ cho phần nội dung) đánh dấu **mọi** xung đột của đường dẫn là đã giải quyết, làm mất thay đổi thuộc tính đến (tệp `.prej` bị xóa). Test svn thật `TestSVNTextAndPropertyConflictRefused`.
**Quyết định (sửa sau review vòng 1):** `WorkingHash` được tính từ chính các byte đã đọc để lấy nội dung (Git và SVN), không đọc tệp lần hai — **Lý do:** hash luôn mô tả đúng nội dung người dùng thấy; giữa hai lần đọc tệp có thể bị đổi. Thêm `fsx.HashBytes`.
**Quyết định:** đường dẫn tệp `.mine/.rN` lấy từ XML của svn phải nằm trong working copy, nếu không thì lỗi `path_outside_repo`; tệp chưa được quản lý (`W155010`) → `not_conflicted` — **Lý do:** không đọc tệp tùy ý ngoài repo; tệp mới chưa add không phải xung đột.
**Quyết định:** squash merge dừng vì xung đột trả lỗi có mã `squash_conflicts` (không phải `nil`) và App vẫn phát `repo:changed` cho riêng mã này; giao diện hiện như một lần "dừng lại" (thông báo info, đóng hộp thoại) chứ không phải lỗi đỏ — **Lý do:** squash không để lại MERGE_HEAD nên không có `Operation`/banner; nếu trả `nil` thì giao diện không phân biệt được với thành công. Có test git thật `TestSquashMergeConflictsReported`.
**Quyết định:** ô commit: chỉ tắt nút **Commit** (khi đã gõ nội dung) lúc cherry-pick/revert mà chưa stage gì; nút **Tiếp tục** vẫn bật — **Lý do:** ở trạng thái chỉ còn sequencer (commit đang dừng đã được commit tay) thì không có gì staged nhưng Tiếp tục vẫn hợp lệ để áp dụng các commit còn lại; giao diện không phân biệt được hai trạng thái này. Nếu commit thực sự rỗng, Tiếp tục đã trả `op_empty_commit` (gợi ý Bỏ qua).
**Quyết định (sửa sau review vòng 1):** khung kết quả bắt đầu **từ chính tệp làm việc** khi tệp còn dấu xung đột: mỗi khối `<<<<<<< … ======= … >>>>>>>` (kể cả khối kiểu diff3 có `|||||||` base, nhãn SVN `.mine/.rN`, CRLF) là một đoạn xung đột, phần ngoài khối giữ nguyên văn (`parseMarkers` trong `merge3.ts`); chỉ khi tệp không còn dấu (hoặc dấu lệch, không đọc được) mới dựng bằng diff3 của các stage, và khi đó nếu tệp trên đĩa khác thì hiện "Tệp trên đĩa khác bản gộp này" + "Dùng tệp trên đĩa". Hai khung bên vẫn tô theo diff3 của stage — **Lý do:** bản đầu luôn dựng lại từ stage nên nếu người dùng đã giải quyết một phần (hoặc sửa dòng ngoài xung đột) ở trình soạn thảo khác, bấm Lưu sẽ âm thầm ghi đè các chỉnh sửa đó (kiểm tra "tệp cũ" vẫn qua vì tệp không đổi kể từ lúc mở). Nay mở ra rồi lưu không chọn gì sẽ ghi lại đúng tệp cũ.
**Quyết định:** đoạn xung đột được coi là "chưa giải quyết" khi nó còn đúng nguyên văn dấu xung đột ban đầu; sửa tay bất cứ chỗ nào trong đoạn cũng tính là đã giải quyết. Lưu khi còn đoạn chưa giải quyết hoặc còn dòng `<<<<<<<`/`>>>>>>>` thì hỏi xác nhận (nút nguy hiểm "Vẫn lưu") — **Lý do:** đơn giản, dễ đoán; vẫn cho phép cố ý giữ dấu (vd. tệp tài liệu nói về git) nhưng không để lỡ tay.
**Quyết định:** CodeMirror được đặt `lineSeparator` đúng bằng kiểu xuống dòng chủ đạo của tệp, và mọi vị trí chuỗi được đổi sang vị trí tài liệu (`docPositions`) — **Lý do:** mặc định CodeMirror chuẩn hoá `\r\n` thành `\n` khi xuất văn bản, tức là lưu sẽ âm thầm đổi CRLF → LF cả tệp. Test `merge-cm.test.ts` chứng minh lưu lại đúng từng byte, kể cả tệp lẫn kiểu xuống dòng (`\n` lẻ trong tệp CRLF, `\r` lẻ trong tệp LF).
**Quyết định:** các thay đổi kề nhau ở hai phía (vd. phía này sửa dòng 2, phía kia sửa dòng 3) được tính là một xung đột; khi diff vượt ngân sách (Myers) cả tệp thành một xung đột — **Lý do:** giống cách git làm (an toàn hơn tự gộp); ngân sách tránh treo giao diện với tệp lớn.
**Quyết định:** chỉnh sửa chưa lưu được giữ khi quay lại Local Changes (view được giữ sống như các view khác); chỉ khi chuyển sang tệp khác, Tải lại hoặc "Dùng tệp trên đĩa" mới hỏi "Bỏ chỉnh sửa chưa lưu?" — **Lý do:** không mất công sức người dùng vì bấm nhầm.
**Quyết định:** nhãn nút theo đúng brief ("Lấy ours / Lấy theirs / Cả hai (ours trước)…", "Dùng tệp ours/theirs"), còn tiêu đề khung ghi rõ vai trò + tên ("Upstream (ours) — main"), aria-label của nút ghi đủ tên phía — **Lý do:** khi rebase người dùng vẫn biết "ours" là bên nào.
**Quyết định:** xuất `diffTheme`, `diffHighlight`, `loadLanguage` từ `DiffView.svelte` để trình gộp dùng chung giao diện/tô màu cú pháp; dùng `minimalSetup` của gói `codemirror` (đã là dependency) cho khung kết quả (undo/redo, phím mặc định) — **Lý do:** cùng một diện mạo ở hai theme, không thêm dependency mới.

**Kết quả kiểm tra:**
- Go (repo git/svn thật): `internal/fsx/replace_test.go` (6 test: ghi khi đúng, từ chối khi cũ, tạo tệp mới, từ chối không-UTF-8/thư mục, từ chối thư mục cha là symlink, hash). `internal/vcs/git/conflict_test.go`: `TestGitConflictSides`, `TestGitConflictSidesRebaseLabels`, `TestGitConflictSidesCherryPickLabels`, `TestGitConflictSidesAddAdd`, `TestGitConflictSidesModifyDelete`, `TestGitResolveSideDeleteAndKeep`, `TestGitResolveSideWholeFile`, `TestGitConflictSidesBinary`, `TestGitResolveContentStages`, `TestResolveContentRejectsStale`, `TestResolveContentRefusesLinkParent`, `TestSquashMergeConflictsReported`, `TestSkipInSequencerOnlyState`, `TestConflicts3Capability`. `internal/vcs/svn/conflict_test.go` (xung đột tạo bằng `svn update` từ hai working copy): `TestSVNConflictSides` (kèm tree conflict → `tree_conflict`, tệp chưa quản lý → `not_conflicted`), `TestSVNResolveContent`, `TestSVNResolveSide`, `TestSVNResolveContentRefusesLinkParent`, `TestSVNConflicts3Capability`. App: `TestConflictBindingsUnsupported`, `TestConflictBindingsCallRepo`, `TestSquashConflictsStillEmitsChanged`. Mọi test được viết trước và thấy đỏ (build lỗi / sai mã) trước khi cài đặt.
- Sửa sau review vòng 1: Vitest `merge3.test.ts` +3 (`parseMarkers`: tệp đã giải quyết một phần giữ nguyên chỉnh sửa, khối diff3/nhãn SVN/CRLF, dấu lệch → null); e2e `merge-editor.spec.ts` +1 (tệp đã giải quyết một phần bên ngoài: kết quả giữ "HEADER edited"/"alpha MANUAL", chỉ còn 1 xung đột, lưu giữ nguyên chỉnh sửa); Go svn `TestSVNTextAndPropertyConflictRefused` (đỏ trước khi sửa: `got <nil>`).
- Vitest: `merge3.test.ts` (13 test: tự gộp thay đổi không chồng nhau, cùng sửa hai phía, xung đột thật + mọi lựa chọn, chèn cuối tệp, dòng cuối không có `\n`, base rỗng (add/add), xóa một phía, thay đổi kề nhau, dấu CRLF, vị trí đoạn, vượt ngân sách), `merge-cm.test.ts` (5 test: giữ nguyên CRLF/xuống dòng lẫn, theo dõi vùng qua chỉnh sửa và lựa chọn), `operation.test.ts` +1.
- E2E mới `e2e/merge-editor.spec.ts` (4 test, dev-mock): mở từ banner, Lấy theirs, F7, Cả hai, Lưu gửi đúng `expectedWorking` + nội dung, tự chuyển sang tệp kế tiếp; lưu khi còn xung đột thì hỏi; double-click dòng xung đột, "Dùng tệp theirs" gửi đúng hash, quay lại; SVN Enter mở với nhãn vai trò SVN.
- Cổng: `go build/vet/test ./...` qua; `GOOS=darwin GOARCH=arm64 go vet ./...` qua; `svelte-check` 0 lỗi 0 cảnh báo; 320 unit test; e2e 93/93 (không tính perf). Ảnh mẫu thị giác không đổi. Đã chụp màn hình trình gộp ở theme tối và sáng để kiểm tra bằng mắt.

**Chưa kiểm chứng:** chưa chạy trong cửa sổ Wails thật (chỉ dev-mock + test Go với git/svn thật); xung đột do `svn merge` / `svn switch` chưa có test (cùng định dạng XML, chỉ test `svn update`); xung đột thuộc tính SVN chỉ có hướng dẫn, không có nút; thông báo "Tệp trên đĩa khác bản gộp này" chưa có e2e; tệp nhị phân SVN (svn:mime-type) chưa có test riêng; F7 trên macOS chưa thử (phím chức năng có thể cần Fn).

### Task 7 — Lịch sử tệp và Blame (Git + SVN)

**Đã làm:**
- Backend: `vcs.Blamer` (`Blame(path, rev)`), `vcs.FileHistorian` (`FileLog(path, q)`), cờ `Capabilities.Blame/FileHistory`, `BlameLine` (thêm `Text` và `Uncommitted`), `Commit.Path/OldPath`. Git: `git blame --porcelain` và `git log --follow -M --name-status -z`; SVN: `svn blame --xml` (+ `svn cat` lấy nội dung, + một lần `svn log` lấy thông điệp) và `svn log --xml -v` đi theo copy/rename. Binding `App.Blame`, `App.FileLog`.
- Giao diện: view "Lịch sử tệp" (danh sách commit bên trái dùng lại `HistoryPager` + `VirtualList`, diff bên phải dùng lại `DiffView`/`DiffError`) và view "Blame" (CodeMirror, cùng theme/highlight với DiffView, gutter tác giả/ngày/mã ngắn, nhóm các dòng liên tiếp cùng commit, thanh màu theo commit). Cả hai giữ sống trong `RepoView` như các view khác, có nút Quay lại về view trước đó.
- Điểm vào: menu chuột phải của mọi hàng tệp trong `FileList` (Thay đổi cục bộ, danh sách tệp của commit/stash) và lệnh `file.history` / `file.blame` (menu Repository, bật khi có một tệp đang chọn). Bấm vào commit ở gutter (hoặc Enter ở dòng hiện tại) chuyển sang History và chọn commit đó; nếu commit chưa nằm trong các trang đã tải thì tìm theo hash (`LogQuery.Search` kind `hash` của Task 2).
- i18n vi + en (giao diện, menu, mã lỗi `blame_binary`, `blame_not_utf8`, `blame_untracked`, `invalid_revision`).

**Quyết định:** `BlameLine` có thêm `Text` (nội dung dòng) — **Lý do:** giao diện cần hiển thị mã nguồn cạnh gutter; lấy từ chính `git blame --porcelain` nên không cần gọi thêm (SVN thì lấy bằng `svn cat`, kiểm tra luôn nhị phân/không-UTF-8 trước khi blame).
**Quyết định:** `Commit` có thêm `OldPath` ngoài `Path` đã nêu — **Lý do:** `DiffRequest` cần đường dẫn cũ để diff đúng commit đổi tên (`commit^` đọc theo `OldPath`).
**Quyết định:** dòng chưa commit của Git trả `Hash` 40 số 0 + `Uncommitted=true`, tác giả/tóm tắt để trống; giao diện hiển thị "Chưa commit"/"Not committed yet" — **Lý do:** đúng yêu cầu của brief, không để chuỗi "Not Committed Yet" của git lọt vào dữ liệu.
**Quyết định:** `FileLog` của Git lấy `Skip+Limit` commit rồi cắt `Skip` ở phía Go thay vì dùng `--skip` — **Lý do:** `--skip` kết hợp `--follow` đếm sai (bỏ qua trước khi lọc đổi tên); đã thấy test phân trang sai khi dùng `--skip`. Chi phí O(Skip+Limit) mỗi trang, chấp nhận được.
**Quyết định:** `FileLog` SVN không dùng cache phân trang của `Log` mà gọi `svn log -v -l Skip+Limit` — **Lý do:** log theo một tệp có ít bản ghi, và cần danh sách đường dẫn đã thay đổi (`-v`) để lần theo copy/rename từ bản mới nhất; với working copy là thư mục nhánh, lịch sử trước khi tạo nhánh hiện đường dẫn `^/trunk/...` (cùng quy ước với `CommitFiles`, `FileDiff` đã hiểu được).
**Quyết định:** Blame hiển thị bằng CodeMirror (gutter tùy biến) thay vì danh sách ảo tự dựng — **Lý do:** CodeMirror chỉ dựng các dòng nhìn thấy (6000 dòng vẫn mượt, e2e kiểm tra < 300 dòng DOM) và dùng chung theme/highlight của DiffView; tệp quá 1 triệu ký tự bỏ highlight như DiffView.
**Quyết định:** bàn phím cho Blame: mũi tên/PageUp/PageDown/Home/End đổi dòng hiện tại, Enter mở commit, thanh trạng thái (`role=status`) đọc tác giả/ngày/tóm tắt của dòng — **Lý do:** gutter của CodeMirror bị ẩn với trình đọc màn hình, cần đường đi bằng bàn phím.
**Quyết định:** danh sách commit của Lịch sử tệp không có tìm kiếm và không có đồ thị; `LogQuery.Search/All` bị bỏ qua — **Lý do:** brief không yêu cầu; lịch sử một tệp là danh sách tuyến tính.
**Quyết định:** mục "Blame" ẩn với hàng đã xóa/chưa theo dõi (untracked), "Lịch sử tệp" vẫn hiện; lệnh `file.blame` tắt tương ứng — **Lý do:** tệp đã xóa/chưa theo dõi không có blame, còn lịch sử của tệp đã xóa vẫn có ý nghĩa.
**Quyết định:** lệnh `file.history`/`file.blame` không gán phím tắt, nằm trong menu Repository — **Lý do:** tránh đụng phím tắt hiện có và khác biệt Ctrl/Cmd trên macOS; mục tiêu là lệnh trên hàng đang chọn (`FileList` công bố tệp đang chọn qua `fileViews.focus`).
**Quyết định:** Blame chỉ tải lại khi đổi tệp, khi refs/lịch sử đổi hoặc bấm nút tải lại, không tải lại theo mọi thay đổi cây làm việc — **Lý do:** tránh chạy `git blame` lại liên tục khi watcher báo; blame của dòng chưa commit có thể cũ cho tới khi bấm Tải lại.

**Kiểm thử:**
- Go (git/svn thật): `TestGitBlame`, `TestBlameUncommittedLines`, `TestBlameRejectsBinaryAndNonUTF8`, `TestBlameKeepsCRLFOutOfText`, `TestGitFileLogFollowsRename` (phân trang + đổi tên), `TestFileLogEmptyAndUnborn`; `TestSVNBlame`, `TestSVNBlameBinaryAndMissing`, `TestSVNFileLog` (đổi tên + phân trang), `TestSVNFileLogBranchSubfolder` (WC là thư mục nhánh, diff commit trước nhánh bằng đường dẫn `^/trunk`); `TestBlameBindings`, `TestBlameBindingsUnsupported` (App).
- Vitest: `blame-logic.test.ts` (7 test: nhóm dòng, dòng chưa commit, 5000 dòng, tìm nhóm, mã ngắn/màu).
- E2E mới `e2e/blame.spec.ts` (7 test, dev-mock): mở Blame từ menu chuột phải (gutter, "Not committed yet", mũi tên + thanh trạng thái, Quay lại), bấm gutter nhảy sang History và chọn commit, lệnh menu Repository, tệp 6000 dòng, thông báo nhị phân/không-UTF-8 và hàng untracked không có Blame, Lịch sử tệp gửi đúng `path/oldPath` qua đổi tên, SVN (blame, sang Lịch sử tệp).
- Cổng: xem báo cáo (go build/vet/test, `GOOS=darwin GOARCH=arm64 go vet`, svelte-check, vitest, e2e).

**Chưa kiểm chứng:** chưa chạy trong cửa sổ Wails thật (chỉ dev-mock + test Go với git/svn thật); chưa thử blame ở một revision cũ từ giao diện (backend hỗ trợ tham số `rev`, giao diện chỉ gọi với bản làm việc); SVN blame với thuộc tính `svn:eol-style` khác `\n` chưa thử; không có `--use-merge-history` cho SVN blame; blame SVN của tệp sửa cục bộ hiển thị theo BASE (không có dòng "chưa commit"); Git blame bỏ qua `.git-blame-ignore-revs` mặc định của git (không cấu hình); chưa đo hiệu năng blame của tệp rất lớn (>100k dòng) trên git thật.

**Sửa sau review (vòng 1):**
**Quyết định:** hàng tệp của commit mở Blame tại chính commit đó (`rev` = hash, đường dẫn = đường dẫn tại commit); hàng của stash không có Blame (ref stash dịch chuyển, không có revision ổn định) nhưng vẫn có Lịch sử tệp — **Lý do:** trước đây Blame luôn chạy trên tệp làm việc hiện tại nên sai với tệp đổi tên/đã xóa. Lịch sử tệp của hàng commit vẫn tính từ HEAD (`FileLog` chưa có tham số revision).
**Quyết định:** tệp đang chọn cho lệnh `file.history`/`file.blame` được lưu theo từng view (`fileViews.focus[repo][view]`), lệnh chỉ đọc danh sách của view đang hiển thị — **Lý do:** Thay đổi cục bộ và danh sách tệp của commit trước đây ghi đè lẫn nhau.
**Quyết định:** đường dẫn tương đối của SVN Blame có tiền tố `./` (`svn cat/blame/log ./-notes.txt@`) — **Lý do:** tệp tên bắt đầu bằng `-` bị hiểu là tùy chọn; chỉ sửa mã Task 7, không động tới các lệnh SVN khác (sẽ có task rà soát).
- Test thêm: `TestSVNBlameLeadingDashFile` (đã xác nhận fail trước khi sửa: `invalid option character: n`), `TestSVNBlameBranchSubfolder` (dòng từ revision trước khi tạo nhánh cùng tóm tắt), `file-views.test.ts` (5 test), 2 e2e (Blame tại commit, lệnh theo view đang hiển thị).
- Chưa làm (tùy chọn): dùng chung snippet hàng/phím của History với Lịch sử tệp; xóa bộ lọc hash sau khi nhảy tới commit.

### Task 8 — Clone và khởi tạo repo Git, màn hình chào

**Đã làm:**
- Backend `internal/vcs/git/clone.go`: `Clone` (`git clone --progress [--recurse-submodules] -- <nguồn> <đích>`), `Init`, `ValidateCloneSource`, `CloneFolderName`. App: `StartClone(url, dir, recursive) string`, `CancelClone()`, `InitRepo(dir)`.
- `OpDone` có thêm `repo` (RepoInfo vừa mở khi clone xong); sự kiện `op:progress`/`op:done` của clone mang `repoId:""`, `kind:"clone"`.
- Frontend: `CloneDialog.svelte` (thanh tab nguồn — hiện có tab "URL", sẵn chỗ thêm tab GitHub ở Task 8B; thư mục cha, tên thư mục tự lấy từ URL, checkbox submodule, tiến độ %, hủy), lệnh `file.clone` / `file.init` (menu File), Welcome có 4 nút Mở / Clone / Tạo repo mới / Checkout SVN, mock + e2e (`e2e/clone.spec.ts`), mã lỗi mới có đủ vi/en.

**Quyết định:** Dùng chung bảng `a.ops` và sự kiện op với fetch/pull/push, thêm `startRepoless` (slot `repoID==""`, mỗi lúc chỉ một clone) thay vì nhân đôi cơ chế — **Lý do:** `startOp` bắt buộc có repo đã mở; tái dùng giữ nguyên cách hủy khi tắt app (`shutdown` hủy mọi op).
**Quyết định:** Không thêm capability `Clone` — **Lý do:** clone là thao tác cấp ứng dụng (chưa có repo), capability là theo từng repo.
**Quyết định:** `StartClone` có thêm tham số `recursive bool` ngoài `(url, dir)` của brief — **Lý do:** dialog có checkbox submodule.
**Quyết định:** Clone chỉ chấp nhận thư mục đích chưa tồn tại hoặc rỗng; ngược lại trả `dir_not_empty` trước khi chạy git và không đụng vào gì — **Lý do:** không bao giờ được xóa dữ liệu của người dùng.
**Quyết định:** Khi hủy/lỗi: thư mục do clone tạo ra thì xóa hẳn; thư mục rỗng có sẵn người dùng chọn thì giữ lại thư mục nhưng dọn sạch phần bên trong (vốn rỗng trước khi clone, nên mọi thứ trong đó là do clone) — **Lý do:** git khi bị kill (cây tiến trình) không tự dọn được; không xóa thư mục người dùng đã chọn. Các thư mục cha do git tạo thêm (nếu có) được giữ nguyên (rỗng, vô hại).
**Quyết định:** Kiểm tra URL: chấp nhận https/http/ssh/git/file, `user@host:path`, đường dẫn cục bộ (kể cả `C:\…`); từ chối chuỗi bắt đầu bằng `-`, chứa `::` (transport helper như `ext::`) và scheme lạ; luôn truyền `--` trước nguồn — **Lý do:** chống chèn tùy chọn/`ext::` chạy lệnh tùy ý. Frontend có bản kiểm tra tương đương (`lib/clone.ts`) chỉ để báo sớm.
**Quyết định:** Mã lỗi mới `git_auth_failed` (stderr chứa "Authentication failed", "could not read Username", "terminal prompts disabled", "Permission denied (publickey", 401/403…), URL trong thông báo đã bỏ `user:pass@`; mã khác `invalid_clone_url`, `dir_not_empty`, `already_repo` — **Lý do:** trước đây git chưa có mã lỗi xác thực (chỉ SVN có `svn_auth_required`); `GIT_TERMINAL_PROMPT=0` nên git không hỏi trong console, Git Credential Manager (hộp thoại GUI) vẫn dùng được với https.
**Quyết định:** `InitRepo` từ chối với `already_repo` khi chính thư mục đó đã có `.git`; thư mục nằm *trong* repo khác vẫn cho init (git cho phép repo lồng nhau) — **Lý do:** init lại trên repo gốc vô nghĩa, còn repo lồng nhau là nhu cầu hợp lệ. Nhánh mặc định theo `init.defaultBranch` của người dùng (git tự xử lý).
**Quyết định:** "Tạo repo mới" không có dialog riêng: chọn thư mục bằng hộp thoại hệ thống (tạo thư mục mới được) rồi `git init` + mở tab; lỗi hiện bằng toast — **Lý do:** chỉ một input, đỡ thêm màn hình.
**Quyết định:** Dialog Clone chuyển focus sang nút Hủy khi đang clone — **Lý do:** các ô nhập/nút Clone bị disable làm mất focus nên phím Escape không tới được dialog (phát hiện bằng e2e).
**Quyết định:** Card Welcome rộng 560→680px để 4 nút nằm cùng một hàng; baseline `welcome-dark/light.png` đã cập nhật (đã xem ảnh thực tế) — **Lý do:** thay đổi giao diện có chủ đích.
**Quyết định:** `OpDone.kind` thêm `'clone'` và bộ theo dõi op theo repo (`ops-tracker`) bỏ qua sự kiện `repoId:""` — **Lý do:** dialog tự xử lý clone, tránh làm đầy buffer của tracker.

**Kiểm thử:** Go: `TestCloneLocalRepo` (file:// và đường dẫn), `TestCloneIntoNonEmptyDirRejected`, `TestCloneCancelRemovesPartialDir`, `TestCloneCancelKeepsPreexistingEmptyDir`, `TestCloneRecursiveSubmodules`, `TestInitRepo`, `TestInitRepoRespectsDefaultBranch`, kiểm tra URL/tên thư mục/nhận diện lỗi xác thực; ở tầng App: `TestStartCloneOpensRepo`, `TestStartCloneNonEmptyDir`, `TestStartCloneOneAtATimeAndCancel`, `TestInitRepoOpensRepo`. Vitest `clone.test.ts`. Playwright `clone.spec.ts` (6 ca).
**Chưa kiểm chứng:** hủy clone với git thật trên mạng chậm (test hủy dùng giả lập `cloneStream` + test hủy cây tiến trình có sẵn của execx); đăng nhập thật qua Git Credential Manager/SSH; build trên macOS (chỉ chạy `GOOS=darwin go vet`).

**Sửa sau review Task 8 (vòng 1):**
**Quyết định:** Thư mục đích được "chiếm" trước khi chạy git: chưa tồn tại thì `os.Mkdir` (nguyên tử, lỗi nếu giữa chừng có ai tạo), đã tồn tại thì phải rỗng — **Lý do:** bỏ TOCTOU của kiểm tra `stat` rồi mới chạy.
**Quyết định:** Quy tắc dọn khi hủy/lỗi — chỉ xóa thứ git đã ghi: (1) `git ls-tree -r -z HEAD` trong thư mục đích → xóa từng tệp thuộc cây HEAD (submodule chỉ xóa nếu đã được git khởi tạo, tức có `.git`), (2) xóa các thư mục con rỗng bằng `os.Remove` (không bao giờ RemoveAll), (3) xóa `.git`, (4) xóa chính thư mục đích chỉ khi do Clone tạo và đã rỗng. Tệp do chương trình khác thêm vào trong lúc clone được giữ nguyên (thư mục chứa chúng cũng giữ lại, không báo lỗi) — **Lý do:** thư mục rỗng lúc bắt đầu nên `.git` và các tệp của cây HEAD chắc chắn do git ghi; không dùng `RemoveAll` trên thư mục người dùng.
**Quyết định:** Dọn không được (vd. Windows còn giữ handle sau khi kill git) → thử lại 5 lần (150 ms) rồi trả mã `clone_cleanup_failed` kèm đường dẫn còn sót (vi+en); lỗi này được báo kể cả khi người dùng vừa hủy — **Lý do:** không âm thầm bỏ lại rác.
**Quyết định:** Clone đặt `GIT_ALLOW_PROTOCOL=https:http:ssh:git:file` (áp dụng cả submodule); ssh không thể treo vì `git.NewRunner` đã đặt `GIT_SSH_COMMAND` với `BatchMode=yes` chỉ khi người dùng chưa cấu hình ssh riêng (GIT_SSH_COMMAND/GIT_SSH/core.sshCommand) — **Lý do:** chặn transport lạ từ `.gitmodules`; giữ nguyên ssh tùy chỉnh của người dùng.
**Quyết định:** `invalid_clone_url` và `git_auth_failed` chỉ chứa URL đã bỏ userinfo; `redactURL` cắt tại `@` cuối cùng của phần authority (mật khẩu chứa `@`) — **Lý do:** không lộ mật khẩu.
**Kiểm thử thêm:** fake clone nay clone thật rồi chờ hủy; `TestCloneCancelRemovesPartialDir`, `TestCloneCancelKeepsPreexistingEmptyDir` kiểm tra thật sự (tệp đã ghi bị dọn / thư mục có sẵn còn và rỗng), `TestCloneCancelNeverDeletesForeignFiles` (cả hai kiểu thư mục), `TestCloneCleanupFailureIsReported`, `TestRedactURL`, `TestInvalidCloneURLIsRedacted`, `TestCloneCleanupFailureSurvivesCancel` (App). Đã xóa thư mục `.git` rác mà fake cũ tạo trong `internal/vcs/git/`.

### Task 8B — Kết nối GitHub và clone từ danh sách repo

Cách đăng nhập (Git Credential Manager qua `git credential fill`, PAT dự phòng) và cách hiểu spec §2 đã ghi ở mục Q0.8 phía đầu file; không nhắc lại ở đây.

**Đã làm:**
- Gói `internal/github`: `Client` (`User`, `Repos` phân trang theo `Link: rel="next"`), `Fill` / `Approve` (gọi `git credential fill|approve`, token chỉ đi qua stdin).
- App (`internal/app/github.go`): `GitHubConnect`, `GitHubCancelConnect`, `GitHubReconnect`, `GitHubPATConnect`, `GitHubStatus`, `GitHubDisconnect`, `GitHubRepos`, `SetGitHubSSH`. Cài đặt chỉ thêm `githubLogin` và `githubSSH`.
- Giao diện: tab "GitHub" trong dialog Clone (tìm kiếm, danh sách ảo hoá, chip private/fork/archived, ngôn ngữ, ★, thời gian cập nhật, công tắc HTTPS/SSH), dialog "Tài khoản GitHub…" (File menu), nút "Từ GitHub…" ở màn hình chào, mock (`?ghconnected`, `?ghsaved`, `?ghnocred`, `?gh401`, `?ghrate`, `?ghcapped`), e2e `github.spec.ts`.

**Quyết định:** `GitHubStatus` trả struct `{connected, account, savedLogin}` thay vì cặp `(Account, bool)` — **Lý do:** Wails chỉ bind được hàm trả (giá trị, error); thêm `savedLogin` để hiện nút "Kết nối lại".
**Quyết định:** `GitHubRepos` trả `{repos, capped}` và `Client.Repos` trả thêm `capped` — **Lý do:** UI phải báo khi danh sách bị cắt ở 3000 repo.
**Quyết định:** Khi `GET /user` trả 401 (token do helper trả về bị từ chối) chỉ báo `github_auth` và mời dùng PAT; KHÔNG chạy `git credential reject`, và chỉ `approve` sau khi `/user` trả 200 — **Lý do:** reject sẽ xoá thông tin đăng nhập mà `git push` của người dùng đang dùng.
**Quyết định:** Nếu `fill` trả username nhưng mật khẩu rỗng → coi là không có token (`github_no_credential`) — **Lý do:** không có gì để gọi API.
**Quyết định:** `git credential fill` chạy với timeout 5 phút, huỷ được từ giao diện (`GitHubCancelConnect`), không đi qua hàng đợi ghi của repo; kết nối lại lúc mở tab dùng `GCM_INTERACTIVE=never` (im lặng, không bật cửa sổ đăng nhập) — **Lý do:** đăng nhập bằng trình duyệt của GCM có thể mất vài phút; tự động kết nối lại không được làm hiện cửa sổ bất ngờ.
**Quyết định:** Token chỉ gửi tới `https://api.github.com` (host cố định; chỉ hàm test nội bộ đổi được địa chỉ; link `next` sang host khác bị bỏ qua), header `Accept: application/vnd.github+json`, `X-GitHub-Api-Version: 2022-11-28`, `User-Agent: SourceHub`, timeout 30 giây mỗi request — **Lý do:** tránh lộ token và tuân theo khuyến nghị của GitHub.
**Quyết định:** Giới hạn 3000 repo (tải tuần tự), báo trên giao diện khi bị cắt; lựa chọn HTTPS/SSH được lưu trong cài đặt (mặc định HTTPS) — **Lý do:** tài khoản thuộc tổ chức lớn có thể có hàng nghìn repo.
**Quyết định:** Lỗi `approve` (helper không lưu được) bị bỏ qua, phiên vẫn hoạt động; 403 không phải hết quota coi là `github_auth` — **Lý do:** không chặn người dùng chỉ vì kho mật khẩu không ghi được.
**Quyết định:** Liên kết "Dùng Personal Access Token" luôn hiện ở trạng thái chưa kết nối (kể cả khi lỗi) — **Lý do:** trên macOS `credential fill` dùng osxkeychain, không có đăng nhập bằng trình duyệt, nên PAT là đường chính (Task 16).
**Quyết định:** Card màn hình chào rộng 680→860px cho 5 nút; baseline `welcome-*.png` cập nhật — **Lý do:** thay đổi giao diện có chủ đích.

**Kiểm thử:** Go (`httptest` + runner giả): `TestReposPaginates`, `TestReposCapped`, `TestReposDoesNotFollowOffHostLink`, `TestUserUnauthorizedMapsGithubAuth`, `TestRateLimitedMapsCode`, `TestOfflineAndCancel`, `TestCredentialFillParsesToken`, `TestCredentialFillNoTokenCases`, `TestApproveSendsTokenOnStdinOnly`; App: `TestDisconnectDoesNotReject`, `TestPATNeverWrittenToSettings`, `TestGitHubConnectFillsApprovesAndSavesLoginOnly`, `TestGitHubReposUnauthorizedDropsTokenWithoutReject`, … Vitest `github-repos.test.ts`; Playwright `github.spec.ts` (9 ca).
**Chưa kiểm chứng:** chưa gọi GitHub thật và chưa thử với Git Credential Manager thật (đăng nhập trình duyệt); hành vi macOS osxkeychain; thử trên tài khoản có hàng nghìn repo.

**Sửa sau review Task 8B (vòng 1):**
**Quyết định:** 403 kèm `Retry-After`, 403 có "rate limit" trong nội dung, và 429 đều là `github_rate_limited` (giữ nguyên phiên); 403 trơn vẫn là `github_auth` — **Lý do:** giới hạn thứ cấp của GitHub không phải lỗi đăng nhập, trước đây làm người dùng bị ngắt kết nối oan.
**Quyết định:** Cả hai đường `credential fill` đặt `GIT_ASKPASS=`, `SSH_ASKPASS=`, `-c core.askPass=` (chế độ im lặng thêm `GCM_INTERACTIVE=never` và `-c credential.interactive=never`) — **Lý do:** git thử askpass trước khi xét `GIT_TERMINAL_PROMPT`, nên askpass thừa hưởng từ VS Code… có thể bật cửa sổ chỉ vì mở tab, hoặc hỏi mật khẩu tài khoản thay vì token.
**Quyết định:** Đường fill KHÔNG gọi `credential approve` (helper đã có sẵn); đường PAT chỉ `approve` khi `credential fill` im lặng không tìm thấy credential github.com nào, ngược lại giữ PAT trong bộ nhớ cho phiên này — **Lý do:** `approve` có thể ghi đè đăng nhập git của người dùng và làm hỏng `git push`. Chú thích trong hộp PAT (vi+en) đã nói rõ. Điều này thay thế câu "approve sau khi /user trả 200 cho mọi đường" của brief.
**Quyết định:** Thêm: không theo redirect đổi scheme/host (token không bao giờ rời api.github.com); link `next` sang host khác hoặc vượt số trang tối đa (MaxRepos/100+1) → trả danh sách đang có với `capped=true` (UI báo danh sách chưa đầy đủ); PAT phải là ASCII in được, không khoảng trắng/ký tự điều khiển, nếu không trả `github_auth` trước khi gọi bất kỳ request nào; `updated_at` sai định dạng → 0 — **Lý do:** an toàn token và không để dữ liệu lỗi gây thời gian vô nghĩa.
**Kiểm thử thêm:** `TestSecondaryRateLimitsKeepSession`, `TestRedirectToOtherHostRefused`, `TestPageCapStopsEndlessLinks`, `TestMalformedUpdatedAtIsZero`, `TestValidToken`; App: `TestCredRunnerSuppressesAskpass` (runner thật, cả hai chế độ), `TestPATApprovedOnlyWhenNoExistingCredential`, `TestPATNeverWrittenToSettings` (nhánh approve), `TestPATRejectedBeforeAnyRequest`, `TestRateLimitedKeepsSession`.

**Sửa sau review Task 8B (vòng 2):**
**Quyết định:** `Fill` chỉ trả `github_no_credential` khi dòng `fatal:` DUY NHẤT trong stderr là câu của git `could not read (Username|Password) for '…': terminal prompts disabled` và không có dòng `error:` nào (dòng `warning:` được bỏ qua); mọi lỗi khác của helper (khoá keychain, GCM không refresh được, mạng…) và trường hợp có `username` nhưng không có mật khẩu → mã mới `github_credential_store_error` — **Lý do:** chỉ khi git nói rõ "không có credential" thì mới an toàn để lưu PAT; lỗi helper không chứng minh được là chưa có credential. Căn cứ: kiểm thử thật với git + GCM ở chế độ im lặng trên host lạ cho đúng thông báo này (exit 128, không mở cửa sổ).
**Quyết định:** Đường PAT chỉ `approve` khi kết quả là `github_no_credential`; các trường hợp còn lại PAT chỉ sống trong bộ nhớ cho phiên này — **Lý do:** không bao giờ ghi đè đăng nhập git đang có.
**Quyết định:** Đường PAT dùng cùng context huỷ được với "Kết nối" (`GitHubCancelConnect` dừng cả bước xác minh `/user` lẫn `credential fill`) — **Lý do:** các bước này có thể chờ lâu.
**Kiểm thử:** `TestCredentialFillClassifiesFailures` (9 ca), `TestPATNotApprovedWhenFillIsInconclusive`, `TestPATConnectIsCancellable`, `TestPATNeverWrittenToSettings` (nhánh approve với thông báo git đúng chuẩn).

### Task 9 — Bảng lệnh, diff ảnh, xem lại trước khi commit

**Đã làm:**
- Bảng lệnh `Ctrl+Shift+P` (`CommandPalette.svelte`, `fuzzy.ts`, `palette.ts`): tìm mờ trên toàn bộ `commands.ts` (chỉ lệnh đang bật), lệnh dùng gần đây lên đầu, tô sáng ký tự khớp, hiện phím tắt, pattern `combobox` + `listbox` (`aria-activedescendant`), mũi tên / PageUp / PageDown / Enter / Esc, focus trap. Lệnh mới `palette.open` (menu Xem) và `palette.gotoBranch` "Chuyển đến nhánh…" (`Ctrl+P`, menu Repo).
- "Chuyển đến nhánh": liệt kê nhánh cục bộ + từ xa (`api.branches`, bỏ tag và `*/HEAD`) rồi gọi `checkoutBranch` của Task 1 (qua `runMutation`, từ chối khi đang merge/rebase…).
- Diff ảnh: `vcs.FileDiff` thêm `OldImage`/`NewImage` (data URL base64) cho png/jpg/jpeg/gif/bmp/webp/svg/ico ở cả git và svn (`vcs.ImageMIME`, `vcs.ImageDataURL`, `vcs.MaxImageBytes = 10 MiB`). `DiffView` hiển thị `ImageDiff.svelte`: cạnh nhau (kèm kích thước px + dung lượng), kéo ngang (swipe), chồng mờ (onion skin).
- Xem lại trước khi commit: nút "Xem lại" ở hộp commit mở `CommitReview.svelte` (danh sách tệp sẽ commit, diff của tệp đang chọn, nội dung commit, "Đang amend commit <hash>"); nút Commit trong dialog gọi đúng hàm `commit()` của hộp commit.
- `shortcutKeys()` trong `commands.ts` là chỗ duy nhất đổi chuỗi phím tắt thành các phím hiển thị (palette + hộp thoại Phím tắt dùng chung) — sau này chỉ cần đổi một chỗ để hiện ⌘ trên macOS.

**Quyết định:** Lệnh có `scope` (S/U/Delete/]/[ của diff) và lệnh `native` (Cắt/Sao chép/Dán…) bị ẨN khỏi bảng lệnh (không hiện dạng mờ) — **Lý do:** chúng tác động lên vùng đang focus / lựa chọn dòng của diff, mà bảng lệnh (modal) lấy mất focus; chạy từ đây sẽ sai ngữ cảnh. Lệnh bị tắt (`enabled() == false`) cũng ẩn theo yêu cầu "chỉ lệnh đang bật".
**Quyết định:** Lịch sử "dùng gần đây" lưu ở `localStorage` (`sh.paletteRecent`, tối đa 8 lệnh), không qua settings backend — **Lý do:** là tuỳ chọn tiện lợi của từng máy, giống mức zoom hiện có; không cần đổi schema cài đặt/Go. Truy vấn rỗng: lệnh gần đây xếp trước theo thứ tự dùng; có truy vấn: điểm mờ + cộng nhẹ cho lệnh gần đây.
**Quyết định:** Mờ không phân biệt hoa/thường và dấu tiếng Việt (`dong bo` khớp "Đồng bộ"); vị trí khớp là chỉ số ký tự gốc — **Lý do:** người dùng gõ không dấu.
**Quyết định:** "Chuyển đến nhánh…" chọn từ trong bảng lệnh sẽ đổi danh sách ngay trong cùng dialog (không đóng/mở lại); trên SVN lệnh bị tắt (`branchOps=false`) — **Lý do:** tránh nhấp nháy; SVN chưa có checkout nhánh theo Task 1.
**Quyết định:** Ctrl+Shift+P và Ctrl+P không trùng phím nào (có test khớp cả theo `code` cho bố cục không phải US). Khi palette mở, `host.modalOpen()` trả true nên phím tắt toàn cục khác bị chặn.
**Quyết định:** Giới hạn ảnh 10 MB mỗi phía (vượt → `TooLarge`), còn tệp văn bản vẫn 2 MB; ảnh nhị phân luôn `Binary=true` (kèm hai data URL) để giữ tương thích test cũ; SVG giữ nguyên `Old/New` văn bản (nếu ≤ 2 MB) cộng thêm ảnh, `Binary=false`, người dùng chuyển "Hình ảnh / Văn bản" — **Lý do:** SVG vừa là ảnh vừa là mã nguồn. SVG chỉ hiển thị qua `<img src="data:image/svg+xml;base64,…">` (script không chạy), không bao giờ nhúng vào DOM. Với svn, SVG có `svn:mime-type=image/svg+xml` không còn bị coi là nhị phân.
**Quyết định:** Chọn dòng/hunk (Task 3) tắt hẳn với ảnh: ở chế độ ảnh không dựng editor CodeMirror nên không có hunk / `lineTargets`; các lệnh `diff.*` tự tắt — **Lý do:** không có dòng nào để chọn.
**Quyết định:** Nút "Xem lại" bật khi không phải chế độ continue/rebase, không có mutation đang chạy và có tệp đã stage (hoặc đang amend); không cần có nội dung commit mới xem được — nhưng nút Commit trong dialog chỉ bật khi `canCommit` giống nút ngoài. Git: danh sách = `status.staged` (hộp commit không "stage tất cả"); SVN: các dòng "Will commit". Dialog mở qua portal ra `<body>` và đóng trước khi gọi `commit()` — **Lý do:** không nhân đôi logic commit; dialog "needs children" của SVN không bị chồng lên.
**Quyết định:** Diff trong dialog tải lười: chỉ gọi `fileDiff` cho tệp đang chọn (tệp đầu tiên khi mở) — **Lý do:** commit lớn có hàng trăm tệp.

**Kiểm thử:** Go: `TestImageMIME`, `TestImageDataURL`; git `TestImageDiffReturnsDataURLs`, `TestImageDiffSizeCaps`; svn `TestImageDiffReturnsDataURLs` (working/commit, SVG giữ text, 3 MB ok, 11 MB TooLarge). Vitest: `fuzzy.test.ts`, `palette.test.ts` (recent, lệnh scope/native bị ẩn, phím tắt không trùng, `shortcutKeys`), `image-diff.test.ts`. Playwright: `palette.spec.ts` (6 ca: mở, lọc mờ + chạy Fetch bằng Enter, mũi tên/aria-activedescendant/Esc trả focus, focus trap + lệnh bị ẩn, recent trước, Ctrl+P → checkout), `image-review.spec.ts` (3 ca: diff ảnh 3 chế độ, review + Commit + tải lười, Esc/amend).
**Chưa kiểm chứng:** chưa thử trên macOS (⌘ chưa render — chỉ mới có `shortcutKeys`); chưa thử ảnh 10 MB thật trong UI (chỉ test Go); bố cục `Ctrl+P` có thể bị IME/bố cục bàn phím lạ chặn; chưa chạy review với repo SVN thật (mock).

**Sửa sau review Task 9 (vòng 1):**
**Quyết định:** `DiffRequest.KnownImageKey` / `FileDiff.ImageKey` + `ImageUnchanged`: backend băm (sha256) byte hai phía ảnh; nếu khoá khớp khoá client đang giữ thì KHÔNG dựng base64 và không gửi `OldImage/NewImage`, chỉ trả `ImageUnchanged=true`; `LocalChanges` (reload theo status) gửi khoá của diff ảnh đang giữ và điền lại ảnh từ bản đang giữ (`image-cache.ts`) — **Lý do:** mỗi lần status làm mới trước đây gửi lại tới ~27 MB qua cầu Wails + bản sao base64 phía Go. Ảnh đổi nội dung (cùng đường dẫn) cho khoá khác nên vẫn được gửi lại; phần đọc/băm tệp vẫn xảy ra phía Go nhưng không còn truyền/mã hoá.
**Kiểm thử:** Go `TestImageDiffKnownKeySkipsPayload` (git + svn: cùng khoá → bỏ payload; đổi nội dung → gửi lại); Vitest `image-cache.test.ts`; Playwright "a status refresh does not re-transfer an unchanged image".

### Task 10 — SVN: cập nhật lên revision, thao tác tệp

**Đã làm:**
- Giao diện tùy chọn mới trong `internal/vcs/ext.go`: `Updater` (`Update(ctx, rev, progress)`), `FileOps` (`Add`/`Remove(keepLocal)`/`Move`) và `Ignorer` (`Ignore`); cờ `Capabilities.UpdateToRev`, `FileOps`, `Ignore`. `vcs.CheckMove` (`internal/vcs/fileops.go`) là chỗ chung kiểm tra đích khi đổi tên/di chuyển.
- SVN: `Update` (`svn update [-r N] --accept postpone`, xung đột hoãn lại và hiện "conflicted" trong status → mở bằng trình gộp của Task 6), `Add` (`add --parents --force`), `Remove` (`delete --force [--keep-local]`), `Move` (`move --parents`; tệp chưa version thì đổi tên trên đĩa).
- Git: `Add` (= stage), `Remove` (`git rm -r -f [--cached]`), `Move` (`git mv`, tự tạo thư mục đích, tệp chưa theo dõi thì đổi tên trên đĩa), `Ignore` (thêm dòng đã escape vào `.gitignore` gốc).
- App: `AddFiles`, `RemoveFiles`, `MoveFile`, `IgnoreFiles`, `StartUpdate` (qua `startOp`, loại op mới `update`).
- UI: lệnh "Cập nhật lên revision…" (menu Repo, cũng có trong bảng lệnh), hộp thoại `FileOpsDialog` (HEAD hoặc số revision; đổi tên/di chuyển inline), mục "Cập nhật bản làm việc lên rNNN…" trong menu chuột phải của lịch sử SVN, menu chuột phải của hàng tệp: Thêm vào SVN, Bỏ qua (.gitignore), Đổi tên/Di chuyển…, Xóa… (luôn có hộp xác nhận nêu tên tệp, kèm lựa chọn "chỉ ngừng theo dõi, giữ tệp").
- Sửa tồn đọng A (tìm kiếm log SVN) và B (an toàn tham số bắt đầu bằng dấu `-`), xem bên dưới.

**Quyết định:** SVN "Ignore" KHÔNG làm ở task này (chuyển sang Task 11, cần API thuộc tính); mục Ignore ẩn với SVN (`caps.ignore=false`), chỉ Git có — **Lý do:** `svn:ignore` là thuộc tính, cần API property của Task 11.
**Quyết định:** Mục "Thêm vào SVN" chỉ hiện cho SVN; Git không có mục "Add" riêng — **Lý do:** với Git "Add" trùng hoàn toàn với "Stage" đã có trong menu.
**Quyết định:** `Remove` dùng `git rm -f` / `svn delete --force` — **Lý do:** UI đã xác nhận và cảnh báo mất thay đổi chưa commit; không có `-f` thì tệp có thay đổi cục bộ sẽ làm thao tác thất bại một cách khó hiểu. Tệp untracked không có mục "Xóa" (đã có "Hủy thay đổi…" xử lý an toàn hơn).
**Quyết định:** Kiểm tra đích đổi tên ở backend (`vcs.CheckMove`): rỗng, ngoài repo, đường dẫn tuyệt đối, thư mục `.git/.svn`, nguồn không tồn tại, trùng đường dẫn, thư mục vào chính nó, đích đã tồn tại, đi qua symlink/junction; mỗi trường hợp một mã lỗi có chữ vi+en. Hộp thoại kiểm tra nhanh phía client (`file-ops-logic.ts`) và hiện lỗi backend ngay trong hộp thoại — **Lý do:** client không biết tệp đích đã tồn tại hay chưa; chỉ backend mới chắc chắn. Đổi chỉ khác hoa/thường được phép khi nguồn và đích là cùng một tệp (Windows).
**Quyết định:** `Update` đặt `commitRev = 0` — **Lý do:** sau commit, `effectiveRev` ưu tiên revision đã commit cao hơn nên cập nhật LÙI về revision cũ sẽ hiện sai revision (có test `TestSVNUpdateBackwardAfterCommit`).
**Quyết định:** Lịch sử SVN: mục "Cập nhật lên rNNN…" mở hộp thoại điền sẵn revision thay vì chạy ngay — **Lý do:** cập nhật lùi đổi nhiều tệp; cho người dùng xem lại revision trước khi bấm.
**Quyết định:** Thêm loại thao tác nền `update` (thay vì dùng `pull`) và nhớ revision của lần chạy cuối để thử lại sau khi đăng nhập — **Lý do:** `pull` không có tham số revision; tên thao tác/nhãn đang chạy riêng ("Đang cập nhật lên revision…"); sau khi xong báo số tệp xung đột.
**Quyết định:** Sửa A — tìm kiếm log SVN theo cửa sổ 2000 revision: khi cửa sổ lùi tới trước revision đầu tiên của đường dẫn (thư mục tạo bằng `svn mkdir`, không phải copy), svn báo E195012/E160013. Giờ thử lại phần còn lại của cửa sổ đó với `-r hi:1` (svn tự dừng ở revision tạo ra đường dẫn) rồi kết thúc; cửa sổ nằm hẳn trước đường dẫn thì coi là hết lịch sử — **Lý do:** các lỗi khác (mạng, đăng nhập) vẫn được báo như cũ; chỉ hai mã "không có vị trí ở revision này" mới được coi là hết lịch sử. Test `TestLogSearchPathCreatedLater` (cửa sổ 2 và 3: một cửa sổ nằm hẳn trước, một cửa sổ cắt ngang).
**Quyết định:** Sửa B — rà soát mọi chỗ truyền đường dẫn cho svn: lệnh dùng `--targets <tệp>` (add/delete/revert/resolve/info) an toàn sẵn (đã thử: mục `-r@` trong tệp targets không bị đọc như tùy chọn); các chỗ truyền đường dẫn trực tiếp (`FileDiff`: `info`/`cat -r BASE`/`propget`) giờ dùng `localArg` = `./` + đường dẫn + `@`; `Blame` đã đúng từ trước; `Move` dùng `./từ@` và `./đến`. KHÔNG dùng `--`: `r.run` luôn nối `--non-interactive` ở cuối nên sau `--` nó sẽ thành tên tệp (lỗi này lộ ra khi thử, `Move` âm thầm rơi vào nhánh đổi tên trên đĩa) — **Lý do:** `./` đạt cùng mục đích mà không dính vấn đề đó. Test `TestSVNLeadingDashPaths` (tệp `-r`, `--force`, `-m`: add, commit, diff, blame, move qua lại — kiểm tra cả kết quả là rename của svn chứ không phải đổi tên đĩa — và delete).
**Quyết định:** svn+ssh — không cần mã mới: `execx.Runner` chạy lệnh với `os.Environ()` rồi mới nối `Env` của mình (`LC_ALL`, …) nên `SVN_SSH` và `[tunnels]` trong `~/.subversion/config` của người dùng được giữ nguyên; svn tự gọi ssh hệ thống — **Lý do:** đúng yêu cầu "chỉ đảm bảo không xóa `SVN_SSH`". Mật khẩu ssh không hỏi được vì `--non-interactive` (cần khóa/agent).

**Kiểm thử:** Go: svn `TestSVNUpdateToRevision`, `TestSVNUpdateBackwardAfterCommit`, `TestSVNUpdateConflictShowsInStatus`, `TestSVNAddDeleteMove` (gồm kiểm tra đích), `TestSVNRemoveKeepLocal`, `TestSVNLeadingDashPaths`, `TestLogSearchPathCreatedLater`; git `TestGitMoveRename`, `TestRemoveKeepLocal`, `TestGitAddAndIgnore`, `TestIgnoreLine`. Vitest `file-ops-logic.test.ts`. Playwright `file-ops.spec.ts` (7 ca: Add, Delete có xác nhận/giữ tệp, kiểm tra đích đổi tên + lỗi backend, Ignore của Git, hộp thoại cập nhật, HEAD, menu lịch sử). Đã chạy: `go build/vet/test ./...`, `GOOS=darwin GOARCH=arm64 go vet ./...`, `npm run check`, `npm test` (372), Playwright `--grep-invert perf` (135 ca, không cần cập nhật ảnh nền).
**Chưa kiểm chứng:** svn+ssh thật; cập nhật SVN với server http(s) thật (chỉ file://); Windows case-only rename của SVN (chỉ thử với Git); menu mới chưa kiểm tra bằng trình đọc màn hình.

**Sửa sau review Task 10 (vòng 1):**
**Quyết định:** Tìm kiếm log SVN chỉ coi lỗi "không có vị trí ở revision này" là hết lịch sử với cửa sổ CŨ HƠN cửa sổ đầu; lỗi ở cửa sổ đầu (đường dẫn đã mất tại peg, WC cũ) được trả về — **Lý do:** tránh nuốt lỗi thật thành "không có kết quả" (test `TestLogSearchFirstWindowErrorSurfaces`).
**Quyết định:** Đích của `svn move` KHÔNG thêm "@" cuối — **Lý do:** thử với svn 1.14.2 cho thấy đích không bị đọc như peg; thêm "@" sẽ làm tên tệp có "@" thừa. Chỉ nguồn cần "@". Thêm test `TestSVNMoveNamesWithAt`.

### Task 11 — SVN giai đoạn 3: nhánh/tag, switch, merge, khóa, changelist, thuộc tính

**Đã làm:**
- Backend (`internal/vcs/ext.go`, `internal/vcs/svn/`): giao diện tùy chọn `SVNBrancher` (`Layout`, `SVNBranchTag`, `Switch`), `SVNMerger` (`MergeRange`, `MergeAuto`, có `dryRun`), `Locker` (`Lock`/`Unlock`), `Changelister`, `PropertyEditor` (`Properties`/`SetProperty`/`DeleteProperty`) và `Ignorer` cho SVN; cờ `Capabilities.SVNBranch/SVNMerge/Locks/Changelists/Properties` và `Ignore` (nay bật cho SVN). `FileChange` có thêm `Changelist`, `LockOwner`; `Status` có thêm `Locks` (danh sách mọi tệp bị khóa).
- Phân tích `svn status --xml`: nhóm `<changelist>` (nằm cạnh `<target>`, không nằm trong nó) và `<lock>` trong `wc-status`/`repos-status`.
- App (`internal/app/svnext.go`): `SVNLayout`, `SVNBranchTag`, `StartSwitch` và `StartSVNMerge` (qua `startOp`, có tiến trình + hủy), `SVNMergePreview` (dry-run), `LockFiles`, `UnlockFiles`, `ChangelistAdd/Remove`, `Properties`, `SetProperty`, `DeleteProperty`. 6 mã lỗi mới (vi + en).
- Giao diện: hộp thoại `SvnDialog` (tạo nhánh/tag, switch, merge có xem trước dry-run, khóa, thêm vào changelist) và `PropsDialog` (thuộc tính, có preset `svn:ignore`, `svn:externals`, `svn:eol-style`, `svn:mime-type`, `svn:needs-lock`); lệnh mới trong menu Repo + bảng lệnh; mục menu chuột phải của nhánh/tag trong sidebar (Switch, Merge); mục menu tệp (Khóa/Giành khóa/Mở khóa, changelist, Thuộc tính, Bỏ qua = `svn:ignore`); biểu tượng khóa + chủ khóa ở dòng tệp; tiêu đề nhóm changelist trong Thay đổi cục bộ (bấm "Đánh dấu cả nhóm" để chọn cả nhóm cho commit); bảng "Tệp bị khóa".

**Quyết định:** Mọi lệnh svn mới theo quy tắc an toàn tham số của Task 10: đường dẫn WC đi qua `--targets` (`withTargets`) hoặc `./rel@` (`localArg`), URL chỉ nhận khi chứa `://` và không bắt đầu bằng `-` (`^/…` được đổi thành URL tuyệt đối từ gốc repo), tên thuộc tính kiểm bằng regex, tên changelist cấm bắt đầu bằng `-`, khoảng revision merge chỉ nhận `a:b` hoặc `-c a,b` — **Lý do:** `r.run` nối `--non-interactive` SAU các đối số nên không dùng được `--`; kiểm tra cứng đầu vào là cách duy nhất để một giá trị không bị đọc thành tùy chọn.
**Quyết định:** Giá trị thuộc tính (nhất là `svn:ignore`/`svn:externals` nhiều dòng) truyền bằng `-F <tệp tạm>`, không qua argv; thư mục gốc dùng đích `./.@` — **Lý do:** giá trị bắt đầu bằng `-` hoặc chứa xuống dòng không thể làm hỏng dòng lệnh; thư mục gốc cần được đặt thuộc tính (ví dụ ignore tệp ở cấp cao nhất) nhưng `insideRoot` từ chối gốc nên có đường riêng `propTarget`.
**Quyết định:** `Properties` đổi `\r\n` thành `\n` trong giá trị đọc ra — **Lý do:** svn trên Windows in giá trị có CRLF; ghi lại nguyên vậy sẽ bị svn từ chối ("Inconsistent line ending style", E135000) với `svn:ignore`; thuộc tính svn:* luôn dùng LF.
**Quyết định:** SVN Ignore = thêm tên (đã escape ký tự glob `* ? [ ] \`) vào `svn:ignore` của thư mục cha qua API thuộc tính, giữ các dòng cũ, không trùng; với tệp nằm trong thư mục chưa được quản lý thì ignore thư mục chưa quản lý trên cùng (ancestor đầu tiên chưa versioned) — **Lý do:** chỉ thư mục đã versioned mới có thuộc tính; Status liệt kê từng tệp trong thư mục chưa quản lý nên người dùng chọn tệp con, và ignore cả thư mục là kết quả duy nhất khiến tệp đó biến mất khỏi danh sách.
**Quyết định:** Sao chép nhánh/tag là `svn copy --parents -F <msg> URL@rev URL` phía server; bắt buộc thông điệp không rỗng; từ chối khi đích đã tồn tại (`svn_dest_exists`, kiểm bằng `svn info URL@` — cảnh báo W170000 được thêm vào `absentCodes`) — **Lý do:** copy server-side rẻ, không đụng thay đổi chưa commit; kiểm tra tồn tại tránh để svn copy VÀO bên trong thư mục đích đã có (hành vi mặc định của svn khi đích là thư mục). Thông điệp mặc định "Tạo nhánh X" tự điền nhưng người dùng sửa được.
**Quyết định:** Bố cục không chuẩn không bị coi là lỗi: `Layout.Standard=false`, sidebar hiện ghi chú, hộp thoại nhánh/tag yêu cầu nhập URL đầy đủ, Switch/Merge vẫn nhập URL tay — **Lý do:** nhiều repo SVN lâu đời không có trunk/branches/tags; thà cho nhập URL còn hơn khóa tính năng.
**Quyết định:** Merge dry-run chạy ngoài hàng đợi ghi (chỉ đọc) bằng `svn merge --dry-run`, trả danh sách (ký tự hành động + cột thuộc tính + đường dẫn) phân tích từ đầu ra; xem trước bị xóa khi người dùng đổi nguồn/chế độ/revision — **Lý do:** dry-run không đổi WC (test so sánh `svn status --xml` + `proplist` trước/sau và nội dung tệp), không cần chặn các thao tác ghi khác; xem trước cũ có thể lừa người dùng.
**Quyết định:** Merge/Switch là thao tác nền qua `startOp` với kiểu mới `merge`/`switch` (có tiến trình, hủy, thử lại sau khi đăng nhập qua `opArgs`); xung đột được hoãn (`--accept postpone`) và hiện trong Thay đổi cục bộ, thông báo kết thúc đếm số tệp xung đột như Update; lỗi "mixed-revision" (E195020) có mã `svn_merge_mixed_revision` khuyên Update trước — **Lý do:** trình gộp Task 6 đã xử lý xung đột văn bản SVN; merge vào WC nhiều revision là lỗi thường gặp ngay sau commit nên cần thông báo dễ hiểu.
**Quyết định:** MergeAuto dùng merge tự động của svn ≥ 1.8, không có chế độ "reintegrate" riêng — **Lý do:** từ 1.8 `svn merge URL` tự nhận ra việc merge nhánh về trunk; svn tối thiểu của dự án đã ≥ 1.8.
**Quyết định:** Chủ khóa: khóa do WC này giữ lấy từ `svn status --xml` (không tốn mạng, `Mine=true`); khóa của người khác chỉ biết sau "Kiểm tra cập nhật" (Fetch đã chạy `status -u`, nay ghi lại `repos-status/lock` vào bộ nhớ, bị xóa/cập nhật khi Lock/Unlock/Switch) — **Lý do:** yêu cầu "refresh thường không đụng mạng"; Fetch vốn đã gọi mạng nên lấy thêm khóa gần như miễn phí. Giao diện ghi chú rõ điều này ("Khóa của người khác chỉ hiện sau Kiểm tra cập nhật").
**Quyết định:** Khóa/Mở khóa được liệt kê ở bảng "Tệp bị khóa" riêng phía trên danh sách thay đổi (kể cả tệp không đổi), ngoài biểu tượng khóa ở dòng tệp — **Lý do:** tệp bị khóa thường không sửa nên không nằm trong "Thay đổi cục bộ"; không có bảng này người dùng không còn chỗ nào để mở khóa.
**Quyết định:** Giành khóa (`lock --force`) và Phá khóa (`unlock --force`) luôn hỏi xác nhận nêu tên tệp + chủ khóa, nút nguy hiểm, mặc định focus Hủy; mở khóa thường không hỏi — **Lý do:** ràng buộc toàn cục (hành động phá hoại cần xác nhận) và quy tắc của task.
**Quyết định:** Nhóm changelist hiển thị bằng dòng tiêu đề (role=group) ngay trong danh sách ảo của `FileList` (mỗi tiêu đề cao 1 dòng), tệp không thuộc changelist đứng đầu dưới "Không thuộc changelist"; bấm tiêu đề → `Stage` tất cả tệp của nhóm; danh sách "sẽ commit" chỉ hiện nhãn changelist trên từng dòng — **Lý do:** chọn nhóm = đánh dấu cả nhóm cho commit, đúng yêu cầu; không cần đổi API commit. Tệp không đổi nằm trong changelist không hiện (Status chỉ liệt kê thay đổi).
**Quyết định:** Switch sau khi tạo nhánh là tùy chọn trong hộp thoại (bật sẵn với nhánh, tắt với tag) — **Lý do:** quy trình phổ biến "tạo nhánh rồi làm việc trên nhánh" nhưng không ép.

**Kiểm thử:** Go (fixture svn thật): `TestSVNCopyBranch`, `TestSVNSwitch`, `TestSVNMergeRangeAndAuto`, `TestSVNMergeDryRunNoChanges`, `TestSVNLockUnlock` (gồm giành khóa, phá khóa, khóa bởi WC khác sau Fetch), `TestSVNChangelistStatus` (gồm commit qua nhóm), `TestSVNPropertiesRoundTrip` (giá trị bắt đầu bằng `-`, nhiều dòng, tệp tên `-r` và `w@e.txt`, thư mục gốc), `TestSVNIgnoreHidesUnversioned`. Vitest: `svn-ops-logic.test.ts`. Playwright: `svn-ext.spec.ts` (nhánh/tag, bố cục không chuẩn, switch, merge + preview, khóa, xác nhận phá khóa, changelist, thuộc tính); `file-ops.spec.ts` cập nhật vì SVN nay có mục Ignore.
**Chưa kiểm chứng:** server svn http(s)/svn+ssh thật (chỉ `file://`); khóa/giành khóa giữa hai người dùng khác tên (thử bằng hai WC cùng người dùng); `svn merge` reintegrate với svn < 1.8; hiển thị khóa của người khác khi chưa Kiểm tra cập nhật (chủ ý chưa hiện).

**Sửa sau review Task 11 (vòng 1):**
**Quyết định:** `parseMerge` nhận dòng khi BẤT KỲ cột trạng thái nào có ký tự (cột 1 hành động, cột 2 thuộc tính, cột 4 xung đột cây): " U   a.txt" (chỉ đổi thuộc tính) và "   C b.txt" (xung đột cây) không còn bị bỏ; dòng sau "--- Recording mergeinfo" (chỉ là thuộc tính mergeinfo của đích) bị bỏ qua. Merge thật đọc stdout NGUYÊN DẠNG (`runRaw`) vì `runProgress` cắt khoảng trắng đầu dòng — chính là các cột trạng thái — **Lý do:** nếu không, preview có thể báo "Không có gì để merge" hoặc đếm thiếu xung đột. Test: `TestSVNMergePropAndTreeConflict` (dry-run + merge thật), `TestParseMergeColumns`.
**Quyết định:** `Properties` giải mã `encoding="base64"` của `proplist --xml`; giá trị không phải UTF-8 hợp lệ được trả kèm danh sách chỉ-đọc (`PropertiesEx`, `App.Properties` trả `{values, readOnly}`) và `PropsDialog` hiện chúng chỉ xem, tắt nút Lưu — **Lý do:** sửa rồi lưu sẽ ghi base64/ký tự thay thế vào thuộc tính. `Ignore` đọc `svn:ignore` qua cùng đường này. Test: `TestSVNPropertiesBase64` (ký tự điều khiển `\x01` giải mã đúng; byte `0xff` → chỉ đọc).
**Quyết định:** Chỉnh lại ghi chú về CR: `encoding/xml` chỉ chuẩn hóa CR đứng trần; svn trên Windows in xuống dòng dạng thực thể `&#13;&#10;` nên được GIỮ lại, vì vậy `\r\n`→`\n` vẫn cần cho giá trị không phải base64 (bỏ đi thì `svn:ignore` lỗi E135000 — test `TestSVNIgnoreHidesUnversioned` bắt được). Hệ quả: thuộc tính tự đặt chứa CR sẽ mất CR khi sửa và lưu.
**Quyết định:** Bỏ `W170000`/`E170000` khỏi `absentCodes` (lại như cũ) và thu hẹp vào `urlMissing` chỉ dùng cho kiểm tra "đích đã tồn tại" của `SVNBranchTag` (chỉ chấp nhận W170000 + E200009, mã khác là lỗi thật) — **Lý do:** `absentCodes` được dùng cho diff/blame/CheckMove, nơi E170000 "Illegal repository URL" không được coi là "không tồn tại".

### Task 16 — Sẵn sàng build macOS + CI

**Đã làm**
- `platform_darwin.go` / `platform_other.go` (package main): trên macOS cửa sổ dùng `mac.TitleBarHiddenInset()`, bổ sung PATH (`/opt/homebrew/bin`, `/usr/local/bin`, `/opt/local/bin`) vì app mở từ Finder chỉ có PATH tối thiểu.
- `internal/vcs/svn/find.go`: thêm ứng viên `svn` ở Homebrew (Apple silicon/Intel) và MacPorts khi chạy trên darwin.
- Frontend: `lib/platform.ts` (nguồn sự thật về OS), `shortcutKeys/shortcutText/effectiveShortcut/matchShortcut` trong `commands.ts` hiểu macOS (⌘ ⌃ ⌥ ⇧, khớp `metaKey`), `t()` đổi chuỗi "Ctrl+X" trong tooltip thành "⌘X" trên Mac, Welcome/CommitBox không còn hard-code "Ctrl".
- TitleBar: trên Mac chừa 78px cho đèn giao thông, ẩn nút thu nhỏ/phóng to/đóng của app; MenuBar bỏ phím Alt (Option gõ ký tự đặc biệt).
- Menu "Mở trong File Explorer" đổi thành "Hiện trong Finder" / "Reveal in Finder" trên Mac (vi + en). `open <dir>` / `open -a Terminal <dir>` đã có sẵn trong `launch_other.go`.
- GitHub: trên Mac form dán Personal Access Token mở sẵn kèm ghi chú (Keychain không có đăng nhập trình duyệt).
- CI `.github/workflows/macos.yml` (lúc đầu macos-14; ngày 16/12 đổi sang `macos-latest` vì GitHub không còn hỗ trợ runner macos-14): chạy khi push/PR/workflow_dispatch, không cần secret, build universal, ad-hoc codesign, tạo `.dmg`, upload artifact; chạy thêm `go test ./...` (informational, `continue-on-error`).
- dev-mock trả `Environment()` theo `?os=darwin` để test giao diện Mac trong trình duyệt.

**Quyết định**
- **Quyết định:** nguồn sự thật về nền tảng là `Runtime.Environment().platform` của Wails, đọc một lần trong `main.ts` trước khi mount — **Lý do:** không cần binding mới, đồng bộ cho mọi component sau khi mount, và dev-mock giả lập được bằng `?os=darwin`.
- **Quyết định:** trong registry giữ cách viết `Ctrl+...` với nghĩa "Mod"; trên Mac tự đổi sang ⌘/`metaKey`. Ngoại lệ tường minh: `Ctrl+Tab`, `Ctrl+Shift+Tab`, `Ctrl+\``(⌘Tab và ⌘\` là của hệ điều hành → giữ ⌃); `Alt+F4` → ⌘Q, `Ctrl+Y` → ⇧⌘Z — **Lý do:** một nguồn dữ liệu cho cả hai OS, không phải viết lại 40 phím tắt; ngoại lệ đúng thói quen macOS. Có test vitest kiểm tra không trùng phím trên cả hai nền tảng.
- **Quyết định:** trên Mac đặt `Frameless=false` + `TitleBarHiddenInset` thay vì giữ `Frameless=true` — **Lý do:** đọc mã Wails v2.17.2 (`WailsContext.m`): `Frameless` bỏ cờ Titled/Closable nên mất luôn đèn giao thông.
- **Quyết định:** giữ MenuBar trong cửa sổ, KHÔNG làm menu gốc của macOS từ registry — **Lý do:** menu có trạng thái động (enabled, radio, danh sách repo/tab gần đây), nối sang `menu.Menu` của Wails cần đồng bộ hai chiều và không thể kiểm thử ở đây. Wails tự tạo menu App/Edit/Window mặc định khi `Menu == nil` (⌘Q, ⌘C/⌘V, ⌘M), đủ cho thao tác sao chép/dán trong ô nhập. Có thể nâng cấp sau khi chạy thử trên Mac.
- **Quyết định:** không tạo `build/darwin/iconfile.icns` — **Lý do:** Wails (`processDarwinIcon` trong `pkg/commands/build/packager.go`) luôn sinh `iconfile.icns` từ `build/appicon.png` (1024px, đã có) khi đóng gói darwin; Info.plist đã trỏ `iconfile`. Đây là đường đơn giản và đúng nhất, không cần iconutil/Pillow.
- **Quyết định:** workflow dùng `go-version-file: go.mod` và cài `wails` đúng phiên bản trong go.mod (`go list -m`) — **Lý do:** yêu cầu ghi Go 1.27 nhưng go.mod hiện là 1.26.0; một nguồn duy nhất tránh lệch phiên bản.
- **Quyết định:** thêm bước `codesign --sign -` (ad-hoc) — **Lý do:** arm64 cần chữ ký tối thiểu để chạy; không phải chữ ký Developer ID nên Gatekeeper vẫn cảnh báo (xem checklist). Cách thêm ký + notarize thật ghi ở cuối file workflow.
- **Quyết định:** `repoID` vẫn hạ chữ thường đường dẫn (không đổi) — **Lý do:** macOS mặc định APFS không phân biệt hoa/thường nên khớp hành vi Windows; volume phân biệt hoa/thường là rủi ro đã biết, chưa xử lý.
- **Quyết định:** PAT không lưu vào settings/log, không gọi `git credential reject` (giữ nguyên Task 8B) — **Lý do:** ràng buộc bảo mật đã có.

**Kiểm thử**
- `go build/vet/test ./...` (Windows) pass; `GOOS=darwin GOARCH=arm64|amd64 go vet ./...` pass (vet cũng biên dịch cả file `_test.go`). Chạy test thật cho darwin không thực hiện được trên Windows (`-run XXX` tạo file .test không chạy được) nên kiểm chứng bằng vet.
- Lưu ý phạm vi: khi cross-compile từ Windows, `CGO_ENABLED=0` nên các file cgo của Wails (`internal/frontend/desktop/darwin`) không được biên dịch; chúng chỉ được biên dịch thật trong CI trên runner macOS.
- `npm run check`, `npm test` (vitest `platform.test.ts` cho ánh xạ ⌘), Playwright `macos.spec.ts` (cổng 5233) và toàn bộ e2e `--grep-invert perf` pass; baseline hình Windows không đổi.
- Chưa kiểm chứng: toàn bộ chạy thật trên macOS (WKWebView, đèn giao thông, kéo cửa sổ, build universal trong CI, ad-hoc codesign, Keychain). Cú pháp YAML workflow đã parse hợp lệ.

**Cách test trên Mac**
1. Vào GitHub → Actions → workflow `macos` → chạy mới nhất → tải artifact `SourceHub-macos-universal` (file zip chứa `.dmg`).
2. Mở `.dmg`, kéo SourceHub vào Applications. Lần đầu: chuột phải vào app → **Open** → Open (hoặc `xattr -dr com.apple.quarantine /Applications/SourceHub.app`), vì chưa notarize.
3. Kiểm tra: đèn giao thông đỏ/vàng/xanh hiện đúng chỗ, không chồng lên logo/menu, kéo thanh tiêu đề di chuyển được cửa sổ; không có nút thu/phóng/đóng tự vẽ.
4. Phím tắt hiện ⌘ (Welcome: ⌘O; menu; Help → Keyboard Shortcuts); thử ⌘O, ⌘W, ⌘⇧P, ⌘C/⌘V trong ô commit, ⌘Q.
5. Menu Repository → "Reveal in Finder" mở Finder, "Open in Terminal" mở Terminal.
6. Mở repo git (nếu git/svn cài bằng Homebrew, app phải tự tìm thấy); thử fetch/commit; repo SVN nếu có `brew install subversion`.
7. GitHub (Clone → tab GitHub): form PAT hiện sẵn; dán token → kết nối được; thử "Connect" khi Keychain đã có token github.com.
8. Icon ở Dock/Finder đúng icon SourceHub.

### Task 14 — Git: submodule, worktree, LFS, remote

**Đã làm:**
- Backend (`internal/vcs/ext.go`, `internal/vcs/git/{submodule,worktree,lfs,remotes}.go`): giao diện tùy chọn `SubmoduleManager` (`Submodules`, `SubmoduleUpdate`), `WorktreeManager` (`Worktrees`, `WorktreeAdd`, `WorktreeRemove`), `LFSManager` (`LFSInfo`, `LFSTrack`, `LFSPull`), `RemoteManager` (`Remotes`, `RemoteAdd/Remove/Rename/SetURL`); cờ `Capabilities.Submodules/Worktrees/LFS/Remotes` (bật cho Git, SVN trả `unsupported`).
- App (`internal/app/gitextras.go`): các binding tương ứng; `StartSubmoduleUpdate` và `StartLFSPull` chạy qua `startOp` (tiến trình + hủy + thông báo xong như fetch/pull). 14 mã lỗi mới (vi + en).
- Giao diện: sidebar có thêm mục Submodule, Worktree, Git LFS (thu gọn được, cùng kiểu với Stash) và quản lý remote ngay trên mục Remote hiện có (menu chuột phải trên tên remote: Sửa URL, Đổi tên, Xóa; menu mục: Thêm remote). Hộp thoại `GitExtrasDialog` (thêm/sửa URL/đổi tên remote, thêm worktree, theo dõi mẫu LFS). Lệnh mới trong menu Repo + bảng lệnh: Thêm remote, Thêm worktree, Cập nhật tất cả submodule, Theo dõi bằng LFS, LFS pull. Mở submodule/worktree thành tab mới bằng đúng đường mở repo cũ (`openPath`).

**Quyết định:** `git submodule update` đặt `GIT_ALLOW_PROTOCOL=https:http:ssh:git` (danh sách của clone, bỏ `file`); biến `submoduleProtocols` chỉ được test ghi đè để cho phép `file://` trong fixture; mã sản phẩm không bao giờ bật `protocol.file.allow` — **Lý do:** `.gitmodules` của repo lạ có thể trỏ `file://`/đường dẫn cục bộ để sao chép tệp bất kỳ (lớp lỗi CVE-2022-39253) hoặc `ext::` chạy lệnh; `GIT_ALLOW_PROTOCOL` có ưu tiên hơn mọi cấu hình `protocol.*.allow` nên cấu hình repo/người dùng cũng không nới được. Hệ quả: submodule trỏ tới thư mục cục bộ sẽ không cập nhật được từ ứng dụng (phải tự chạy git); test `TestSubmoduleUpdateRefusesFileTransportByDefault` khẳng định điều này.
**Quyết định:** `SubmoduleUpdate` chỉ nhận đường dẫn nằm trong danh sách `git submodule status --recursive` (kiểm trong cùng một job hàng đợi), nếu không là `submodule_unknown`; truyền sau `--` — **Lý do:** đường dẫn lạ/giống tùy chọn không bao giờ tới git. Giữ nguyên quy ước Task 8: `GIT_TERMINAL_PROMPT=0`, ssh BatchMode của `NewRunner` nên không có hộp nhập mật khẩu ẩn; lỗi xác thực hiện thành thông báo lỗi của thao tác (git không có luồng thử lại đăng nhập như SVN).
**Quyết định:** Trạng thái submodule lấy từ ký tự đầu của `git submodule status` (`-` chưa khởi tạo, `+` khác commit đã ghi, `U` xung đột, còn lại ok); "Mở trong tab" bị khóa với submodule chưa khởi tạo — **Lý do:** thư mục rỗng của submodule chưa khởi tạo sẽ bị `detect` đi ngược lên mở repo cha, gây hiểu nhầm.
**Quyết định:** `WorktreeAdd` kiểm tên nhánh bằng `validRefName` (dùng `git check-ref-format`, cấm "-" đầu/khoảng trắng) và đường dẫn phải chưa tồn tại hoặc là thư mục rỗng (`dir_not_empty`), truyền `-b <nhánh> -- <đường dẫn>`; nhánh đang checkout ở worktree khác → `worktree_branch_in_use` — **Lý do:** tránh git hiểu tên/đường dẫn là tùy chọn, và cho thông báo dễ hiểu thay vì lỗi git thô.
**Quyết định:** `WorktreeRemove` từ chối worktree chính (`worktree_main`), worktree mà chính repo này đang mở (`worktree_current`), và (ở tầng App) worktree đang mở ở tab khác (`worktree_open`) — KHÔNG tự đóng tab giúp người dùng; kiểm tra danh sách nằm trong cùng job hàng đợi — **Lý do:** tự đóng tab làm mất trạng thái chưa lưu (trình gộp, thao tác đang chạy) và watcher đang chạy trên thư mục sắp bị xóa; yêu cầu người dùng đóng tab trước đơn giản và an toàn hơn. Giao diện kiểm trước để không gọi backend vô ích.
**Quyết định:** Xóa worktree hai bước: xác nhận thường (nêu đường dẫn, nút nguy hiểm, focus Hủy), nếu git báo `worktree_dirty` mới hiện hộp thứ hai nêu rõ sẽ mất thay đổi chưa commit với nút "Xóa bắt buộc" — `--force` không bao giờ gửi mà chưa qua hộp thứ hai — **Lý do:** ràng buộc toàn cục về `worktree remove --force`; người dùng chỉ phải xác nhận mạnh khi thật sự có dữ liệu có thể mất.
**Quyết định:** Mục Worktree chỉ hiện khi có worktree liên kết (danh sách > 1; worktree chính một mình không có gì để hiện), mục Submodule chỉ hiện khi có submodule, mục LFS chỉ hiện khi `git lfs version` chạy được VÀ đã có mẫu theo dõi hoặc tệp LFS; việc thêm vẫn qua lệnh menu/bảng lệnh/menu chuột phải — **Lý do:** yêu cầu "ẩn khi rỗng hoặc không hỗ trợ"; các snapshot hình ảnh cũ không đổi.
**Quyết định:** `LFSInfo` không bao giờ lỗi vì thiếu git-lfs: trả `Installed=false`, `LFSTrack/LFSPull` khi thiếu → `lfs_not_installed`; mẫu LFS không được rỗng, bắt đầu bằng "-" hoặc chứa ký tự điều khiển (`invalid_lfs_pattern`), truyền `git lfs track -- <mẫu>`; sau track/untrack danh sách LFS được tải lại thủ công vì chỉ `.gitattributes` đổi (không có sự kiện refs) — **Lý do:** thiếu git-lfs là tình huống bình thường, giao diện chỉ cần ẩn; `.gitattributes` hiện như thay đổi thường để người dùng commit.
**Quyết định:** Tên remote hợp lệ khi không rỗng, không bắt đầu bằng "-", không có khoảng trắng/ký tự điều khiển và `git check-ref-format refs/remotes/<tên>/x` chấp nhận (`invalid_remote_name`); URL qua `ValidateCloneSource` của Task 8 (từ chối "-" đầu, `::`/ext, scheme lạ) cộng cấm ký tự điều khiển (`invalid_remote_url`); mọi lệnh remote dùng `--` — **Lý do:** cùng quy tắc an toàn đối số với nhánh/tag.
**Quyết định:** URL remote luôn trả về đã che thông tin đăng nhập: http(s)/ftp bỏ toàn bộ `user[:pass]@` (token thường nằm ở phần user), ssh/git giữ tên người dùng (`git@`) nhưng bỏ `:mật khẩu` (hàm `displayURL` trên nền `redactURL` của Task 8); hộp thoại Sửa URL chỉ ghi lại URL nào người dùng đã đổi — **Lý do:** không bao giờ hiện thông tin đăng nhập; nhưng nếu hiển thị bản đã che rồi ghi lại nguyên văn sẽ lặng lẽ làm mất đăng nhập, nên giá trị không đổi không được ghi. Với ssh, bỏ `git@` sẽ làm hỏng URL khi sửa nên giữ lại.
**Quyết định:** Fetch URL và Push URL luôn là hai ô riêng trong hộp thoại Sửa URL; tooltip của remote ở sidebar chỉ nêu push URL riêng khi khác fetch URL; xóa/đổi tên remote đều có xác nhận (xóa nêu cả hai URL và cảnh báo nhánh remote-tracking cũng bị xóa) — **Lý do:** yêu cầu của task; push URL khác fetch URL là cấu hình dễ bỏ sót.
**Quyết định:** Quản lý remote đặt thẳng trên mục "Remote" hiện có (nút gốc là tên remote, thêm nút cho remote chưa có nhánh nào) thay vì thêm mục thứ hai — **Lý do:** tránh hai mục cùng tên "Remote" gây nhầm; remote chưa fetch vẫn xuất hiện để sửa/xóa.
**Quyết định:** Dữ liệu submodule/worktree/LFS/remote tải cùng lúc với danh sách nhánh (theo `refsVersion`), không theo mỗi lần refresh trạng thái — **Lý do:** `git submodule status --recursive` và `git lfs ls-files` đắt; sự kiện refs đã phát sau mọi thao tác ghi của chính ứng dụng.

**Kiểm thử:** Go: `TestSubmoduleStatusAndUpdate`, `TestSubmoduleUpdateRefusesFileTransportByDefault`, `TestParseSubmoduleStatus`, `TestWorktreeAddListRemove` (đường dẫn có khoảng trắng, nhánh trùng, thư mục không rỗng, worktree chính/hiện tại/lạ, bẩn cần force), `TestParseWorktrees`, `TestLFSInfoWhenMissing` (mô phỏng thiếu git-lfs bằng `lfsProbeArgs`, chạy được cả khi máy đã cài), `TestLFSTrackUntrack` (bỏ qua nếu thiếu git-lfs), `TestRemoteCRUD` (che đăng nhập, tên/URL xấu); app: `TestGitExtrasUnsupported`, `TestWorktreeRemoveRefusesOpenTab`. Vitest: `git-extras.test.ts`. Playwright: `git-extras.spec.ts` (12 ca: remote thêm/trùng/sửa URL/xóa, submodule, worktree mở/xóa/force/đang mở trong tab, thêm worktree, LFS track/untrack/pull, ẩn khi thiếu git-lfs).
**Chưa kiểm chứng:** submodule qua https/ssh thật (chỉ file:// trong fixture); `git lfs pull` tải đối tượng thật từ máy chủ LFS; xóa worktree đang bị khóa (`worktree_locked` chỉ ánh xạ lỗi, chưa có test); worktree của repo bare; giao diện chọn thư mục (`PickFolder`) cho thêm worktree chạy trên Wails thật.
### Task 12 — Trình duyệt repository và đồ thị revision (SVN)

**Đã làm:**
- Backend: giao diện tùy chọn `vcs.RepoBrowser` (`List`, `Cat`, `RevisionGraph`) + cờ `Capabilities.RepoBrowser` (bật cho SVN). Kiểu mới `RemoteEntry`, `GraphLane`, `GraphNode`, `RevGraph`. `internal/vcs/svn/browser.go` (List/Cat), `graph.go` (dựng đồ thị bằng Go). Mã lỗi mới `svn_not_file`, `svn_path_not_found` (vi + en).
- App (`internal/app/browse.go`): `SVNList`, `SVNCat`, `SVNRevisionGraph` kèm `token` và `SVNBrowseCancel(token)`.
- Giao diện: view "Trình duyệt repo" (cây tải lười từng thư mục, xem trước tệp bằng `DiffView`/ảnh, menu chuột phải: sao chép URL, xem log, tạo nhánh/tag từ đây, checkout từ đây, chọn revision) và view "Đồ thị revision" (SVG, mỗi làn là trunk/nhánh/tag, bấm nút mở revision trong Lịch sử). Lệnh `view.repoBrowser`, `view.revGraph` (menu View + bảng lệnh), mục điều hướng ở sidebar. Dev-mock + e2e `svn-browser.spec.ts` (8 ca).

**Quyết định:** `RevisionGraph` trả struct `RevGraph{Lanes, Nodes, Truncated, Scanned, Oldest}` thay vì `[]GraphNode` như brief — **Lý do:** giao diện cần biết còn revision cũ hơn chưa đọc (để hiện "Đọc thêm") và thứ tự các làn; slice thuần không mang được thông tin đó.
**Quyết định:** `Cat` trả `vcs.FileDiff` (New = nội dung, Old = "") và dùng chung phần phát hiện nhị phân/quá lớn/ảnh với `FileDiff` qua hàm tách ra `finishDiff` — **Lý do:** theo phán quyết; một nơi duy nhất quyết định giới hạn 2 MB (ảnh 10 MB) và `FillImages`. Kích thước lấy từ `svn list` trước khi `svn cat`, nên tệp lớn không bị tải vào bộ nhớ. Thêm `NotUTF8` riêng cho `Cat`.
**Quyết định:** Revision chỉ nhận rỗng/HEAD/số (không "r", không âm); URL dùng lại `resolveURL` (từ chối `-…`, xuống dòng, không có `://`); luôn thêm peg tường minh `URL@rev|HEAD` và URL của mục con do backend tạo đã escape (`@` → `%40`) — **Lý do:** `r.run` nối `--non-interactive` sau nên không dùng được `--`; peg tường minh làm tên có "@" ở cuối an toàn. `copySource` phía UI thêm "@" cuối khi tên cuối chứa "@" và không có revision.
**Quyết định:** Đọc mạng không qua `startOp` mà dùng token riêng (`withBrowse`, hủy bằng `SVNBrowseCancel`, hết hạn 60 s); giao diện hủy yêu cầu cũ khi chọn thư mục/revision khác hoặc rời view, và bọc `withAuthRetry` (đăng nhập rồi thử lại một lần) — **Lý do:** `startOp` chỉ cho một thao tác mỗi repo, duyệt repo không được chặn update/commit.
**Quyết định:** Mỗi thư mục một lần `svn list` khi mở rộng (không `--depth infinity`); thư mục lỗi hiện dòng lỗi + nút Thử lại tại chỗ — **Lý do:** repo lớn; lỗi một thư mục không làm hỏng cả cây.
**Quyết định:** Đồ thị đọc `svn log -v --xml -l N` ở gốc repo (mặc định 500, tối đa 5000; giao diện cho chọn 500/1000/2500/5000 và "Đọc thêm"). Nút gồm: tạo (create), tạo bằng copy (nhánh/tag, từ copyfrom), merge, xóa, và revision mới nhất mỗi làn (`head`, gộp vào nút cùng revision nếu có). Làn nhận diện theo bố cục chuẩn có thư mục dự án (`/proj/trunk`, `/proj/branches/x`) — **Lý do:** đúng brief; `move` nhánh hiện thành copy + delete.
**Quyết định:** Phát hiện merge là best effort: chỉ các revision có `prop-mods="true"` trong làn (tối đa 100 gần nhất) được thăm dò bằng `svn diff -c REV --properties-only` và đọc dòng "Merged /nguồn:rA-B"; lỗi thăm dò bị bỏ qua — **Lý do:** `svn log -v` không cho biết thuộc tính nào đổi. **Giới hạn:** merge cũ hơn 100 lần thăm dò, merge không ghi mergeinfo (cherry-pick tay), dải revision hiển thị là dải mergeinfo (có thể rộng hơn phần thực sự được merge) sẽ thiếu/không chính xác.
**Quyết định:** "Xem log" của một mục chuyển sang Lịch sử tại revision thay đổi gần nhất của mục đó — **Lý do:** Lịch sử chỉ có log của bản làm việc; log theo URL tùy ý cần API khác (ngoài phạm vi).
**Quyết định:** Tạo nhánh/tag từ đây dùng lại `SvnDialog` của Task 11 (thêm `source`/`rev` vào yêu cầu); checkout từ đây dùng lại `CheckoutDialog` (thêm `initialUrl`, `host.showCheckout(url?)`) — **Lý do:** không nhân đôi logic.
**Quyết định:** Cập nhật 2 ảnh nền `menu-view-dark/light` — **Lý do:** menu View có thêm 2 mục mới (chủ ý; xem ảnh trước khi cập nhật).
**Quyết định:** Tệp rỗng xem trước hiện "Không có thay đổi" (hành vi sẵn có của `DiffView`) — chấp nhận.

**Kiểm thử:** Go: `TestSVNList`, `TestSVNListRejectsBadInput`, `TestSVNCat`, `TestSVNRevisionGraphBranchesAndTags` (trunk, 2 nhánh, 1 tag, 1 merge), `TestSVNRevisionGraphLimit`, `TestBuildGraphProjectLayoutAndDelete`, app `TestSVNBrowseCancel`, `TestSVNBrowseUnsupported`. Vitest: `repo-browser-logic`, `rev-graph-logic`, `svn-ops-logic`. Đã chạy `go build/vet/test ./...`, `GOOS=darwin GOARCH=arm64 go vet ./...`, `npm run check`, `npm test` (391+), Playwright `--grep-invert perf` (155 ca).
**Chưa kiểm chứng:** server http(s)/svn+ssh thật (chỉ `file://`); đăng nhập giữa chừng khi duyệt; repo hàng chục nghìn revision (hiệu năng đồ thị); trình đọc màn hình.

**Sửa sau review Task 12 (vòng 1):** Dò merge của đồ thị giờ chạy song song (4 worker) trong ngân sách thời gian riêng 20 s; hết giờ thì vẫn dựng đồ thị từ phần đã có và đánh dấu `mergesPartial` (giao diện báo; chỉ hủy của người dùng mới trả lỗi), bỏ qua ứng viên là tệp (mergeinfo nằm trên thư mục) — **Lý do:** server chậm không được làm mất cả đồ thị. View đồ thị chỉ tải lại khi đang hiển thị (ẩn thì đánh dấu stale, tải khi mở lại); trình duyệt repo tải lại các thư mục bị hủy khi hiện lại; `Cat` xác định "là tệp" bằng `svn info` (thư mục chứa một con cùng tên không còn bị nhận nhầm); đồ thị có ghi chú giới hạn dò merge (vi+en).

### Task 13 — Git: rebase tương tác

**Đã làm:**
- Giao diện tùy chọn `vcs.InteractiveRebaser` (`internal/vcs/ext.go`): `RebaseTodo(ctx, base)` liệt kê commit `base..HEAD` (cũ nhất trước, mặc định `pick`, kèm thông điệp đầy đủ), `RunInteractiveRebase(ctx, base, items)`; kiểu `vcs.RebaseItem{Hash, Subject, Action, Message}`; cờ `Capabilities.InteractiveRebase` (chỉ Git).
- Backend Git (`internal/vcs/git/interactive_rebase.go`): ghi todo + file thông điệp vào `<git-dir>/sourcehub-rebase/`, chạy `git rebase -i --no-autosquash <base>` với `GIT_SEQUENCE_EDITOR='cp "$SOURCEHUB_REBASE_TODO"'`, `GIT_EDITOR=:`. `reword` = `pick` + `exec git commit --amend --allow-empty -q -F '<msg>'`. Dừng do xung đột hoặc do `edit` không phải lỗi: trả `nil`, `Status.Operation == "rebase"` và banner Tiếp tục/Bỏ qua/Hủy của Task 5 (xung đột mở trình gộp Task 6) tiếp quản.
- App: `RebaseTodo` (chỉ đọc) và `InteractiveRebase` (ghi, phát `repo:changed{refs:true}`); wails bindings đã sinh lại.
- Mã lỗi mới (vi + en): `rebase_detached`, `rebase_has_merges`, `rebase_nothing`, `rebase_base_not_ancestor`, `rebase_changed`, `rebase_bad_action`, `rebase_squash_first`, `rebase_empty_message` (tái dùng `rebase_dirty`, `operation_in_progress`, `ref_not_found`).
- UI: mục "Rebase tương tác từ đây…" trong menu chuột phải commit ở Lịch sử và lệnh `repo.interactiveRebase` (menu Repo + bảng lệnh, dùng commit đang chọn); hộp thoại `InteractiveRebaseDialog` (kéo thả bằng tay nắm, Alt+↑/↓ trên tay nắm, nút lên/xuống, hộp chọn hành động mỗi dòng, ô thông điệp cho reword/squash, báo lỗi ngay trong hộp thoại, vùng aria-live thông báo vị trí mới). Logic thuần ở `interactive-rebase-logic.ts`. Phím tắt hiển thị qua `shortcutKeys()`.
- `dev-mock`: `RebaseTodo`, `InteractiveRebase` (tham số URL `linear` bỏ qua kiểm tra merge, `rebasestop` làm rebase dừng).

**Quyết định:** "Từ đây" nghĩa là commit được chọn NẰM TRONG danh sách (base = cha của commit đó); commit gốc (không có cha) bị vô hiệu hóa — **Lý do:** người dùng bấm vào commit muốn sửa và mong nó xuất hiện trong danh sách (khác `git rebase -i <commit>` vốn bắt đầu SAU commit đó); hỗ trợ `--root` làm tăng phạm vi rủi ro mà không cần cho yêu cầu.
**Quyết định:** Từ chối khi working tree có thay đổi chưa commit (`rebase_dirty`), KHÔNG dùng `--autostash` — **Lý do:** autostash pop sau rebase có thể xung đột lần nữa, để lại stash và trạng thái khó hiểu giữa chừng; nhất quán với `Rebase` của Task 5; hộp thoại có ghi chú rõ. Git tự kiểm tra trước khi sửa bất kỳ thứ gì (test xác nhận HEAD và tệp bẩn không đổi).
**Quyết định:** Đường dẫn tạm đi qua biến môi trường: sequence editor là `cp "$SOURCEHUB_REBASE_TODO"` (sh tự mở rộng biến, git thêm tệp todo làm `"$@"`), đặt bằng `GIT_SEQUENCE_EDITOR` thay vì `-c sequence.editor` — **Lý do:** biến môi trường của người dùng (`GIT_SEQUENCE_EDITOR`) sẽ đè cấu hình `-c`; đường dẫn có khoảng trắng/nháy/Unicode không bao giờ bị nhúng vào lệnh sh. Biến dùng dấu `/` (Git for Windows).
**Quyết định:** Dòng `exec` trong todo (chạy lại khi Continue sau khi dừng) buộc phải nhúng đường dẫn tệp thông điệp — đường dẫn được dấu `/`, bọc nháy đơn và `'` thành `'\''` (`shQuote`); test với thư mục repo `my repo it's ünï`. Thông điệp nằm trong tệp (`-F`), không bao giờ ở argv — **Lý do:** env không sống qua `rebase --continue` nên không dùng được cho dòng exec; tệp nằm trong git-dir (theo từng worktree, không bị track).
**Quyết định:** Dọn tệp tạm: `<git-dir>/sourcehub-rebase/` bị xóa khi rebase kết thúc ngay, sau `ContinueOp/SkipOp/AbortOp` khi không còn thao tác dở, và (phòng khi rebase kết thúc ngoài app) ngay đầu lần rebase tương tác kế tiếp — **Lý do:** khi dừng giữa chừng, các dòng `exec reword` về sau vẫn cần tệp thông điệp nên không xóa sớm được.
**Quyết định:** `squash` có thông điệp tùy chỉnh được dựng thành `fixup` + `exec git commit --amend -F`; `squash` để trống giữ nguyên hành vi git (nối hai thông điệp, `GIT_EDITOR=:`) — **Lý do:** `GIT_EDITOR` cố định không thể cho từng nhóm squash một thông điệp riêng; cách này cũng chịu được dừng giữa chừng. Giao diện gửi `message` chỉ cho reword và squash có nội dung (`toItems`).
**Quyết định:** Kiểm tra trước khi chạy (backend, và client lặp lại để vô hiệu nút Start): hành động hợp lệ; danh sách đúng bằng tập commit hiện tại (cũ → `rebase_changed`, tránh sửa nhầm khi lịch sử đã đổi); squash/fixup phải có commit được giữ đứng trước (commit `drop` không tính) → `rebase_squash_first`; reword không được trống; không cho drop hết ở phía client — **Lý do:** git sẽ lỗi giữa chừng, để lại rebase dở dang; tốt hơn là từ chối trước khi chạm vào repo.
**Quyết định:** Từ chối HEAD detached (`rebase_detached`), khoảng có merge commit (`rebase_has_merges`, `rev-list --merges`), base không phải tổ tiên của HEAD, khoảng rỗng, và khi đang có thao tác dở (`operation_in_progress`) — **Lý do:** theo yêu cầu "Review focus" (detached HEAD) và vì rebase-merges nằm ngoài phạm vi.
**Quyết định:** Dùng `--no-autosquash` — **Lý do:** cấu hình `rebase.autosquash=true` của người dùng sẽ sắp xếp lại todo trước khi editor chạy; dù editor ghi đè todo, tắt đi cho rõ ràng.
**Quyết định:** Lệnh chạy đồng bộ qua `withRepo` + `runMutation` giống `Rebase` của Task 5 (không dùng `startOp`) — **Lý do:** thao tác cục bộ ngắn, không có tiến trình/hủy; trạng thái dừng được báo qua toast + banner có sẵn.

**Kiểm thử:** Go (`internal/vcs/git/interactive_rebase_test.go`): `TestInteractiveRebaseTodo`, `Reorder`, `SquashFixup`, `SquashCustomMessage`, `Reword` (nháy, `$`, backtick, Unicode, đoạn thứ hai), `RewordRepoPathWithQuote`, `Drop`, `EditStops`, `ConflictStops` (hai lần dừng liên tiếp rồi reword vẫn áp dụng, tệp tạm được dọn), `AbortCleansUp`, `RejectsMerges`, `RejectsDetachedAndDirty`, `Validation`, `DuringOperation`; app `TestInteractiveRebaseBindings`. Vitest `interactive-rebase-logic.test.ts` (8 ca). Playwright `interactive-rebase.spec.ts` (5 ca: merge trong khoảng bị từ chối, commit gốc bị vô hiệu, đổi thứ tự bằng kéo thả + Alt+↓, kiểm tra lỗi squash/reword trống, request gửi đi, squash thông điệp tùy chỉnh + Escape, dừng chuyển sang banner).
**Chưa kiểm chứng:** chạy trên macOS (chỉ `go vet` cross-compile); kéo thả bằng chuột thật trong WebView2 (e2e dùng Chromium); trình đọc màn hình với hộp thoại mới; rebase trong worktree liên kết và repo có hook `prepare-commit-msg`/`commit-msg` làm đổi thông điệp khi `commit --amend`.
**Đã chạy:** `go build/vet/test ./...`, `GOOS=darwin GOARCH=arm64 go vet ./...`, `npm run check`, `npm test` (380 ca), Playwright `--grep-invert perf` (140 ca, không cần cập nhật ảnh nền).

**Sửa vòng 1 (Task 13, sau review):**
**Quyết định:** Bỏ hẳn cách `pick` + `exec git commit --amend -F`; dùng các hành động gốc của git (`reword`, `squash`, `fixup`) và đặt `GIT_EDITOR` là script `editor.sh` trong `<git-dir>/sourcehub-rebase/`. Script đọc dòng cuối của `rebase-merge/done` (commit đang xử lý) rồi chép `<hash đầy đủ>.msg` đè lên tệp thông điệp; không có tệp thì giữ thông điệp mặc định của git. Với chuỗi squash, thông điệp gắn vào commit CUỐI chuỗi (nơi git mở editor); thông điệp squash tùy chỉnh thắng thông điệp reword của đầu chuỗi — **Lý do:** lỗi nghiêm trọng của bản cũ: `rebase --skip` một commit reword bị xung đột vẫn chạy dòng `exec` sau đó và ghi đè thông điệp của commit TRƯỚC. Khóa theo commit nên Skip chỉ bỏ qua; Continue/Skip/Abort của app đặt cùng biến môi trường editor khi `editor.sh` còn tồn tại, nên reword bị dừng vì xung đột vẫn nhận thông điệp khi Continue. Các dòng `drop` được đặt cuối todo để không cắt đứt chuỗi squash.
**Quyết định:** Hook `commit-msg`/`pre-commit` chạy y như reword gốc của git (lỗi hook làm rebase dừng, hiển thị như một lần dừng bình thường, không còn mất thông điệp âm thầm). Đổi lại, thông điệp qua editor chịu `commit.cleanup` mặc định (`strip`): dòng bắt đầu bằng `#` bị git xóa — **Lý do:** đó là hành vi chuẩn của reword; chấp nhận thay cho việc tự chạy commit.
**Quyết định:** Tự kiểm tra working tree bẩn (`status --porcelain --untracked-files=no`) → `rebase_dirty`, đồng thời `-c rebase.autoStash=false` — **Lý do:** `rebase.autoStash=true` làm git âm thầm stash/áp lại, trái quyết định "không autostash". Thêm `-c rebase.updateRefs=false` (dùng `-c` thay cờ `--no-update-refs` để chạy được cả git cũ chưa có cờ) — **Lý do:** ghi đè todo làm mất các dòng `update-ref`, nên tắt tính năng này để kết quả không phụ thuộc cấu hình người dùng.
**Kiểm thử bổ sung:** `TestInteractiveRebaseSkipConflictedRewordKeepsPreviousMessage`, `...SkipConflictedSquashKeepsPreviousMessage`, `...ContinueConflictedRewordAndSquashApplyMessage`, `...RewordSquashChainHeadMessage`, `...DropDoesNotSplitSquashChain`, `...RefusesDirtyWithAutoStashConfig`, `...IgnoresUpdateRefsConfig` (cùng các test cũ vẫn xanh). Giao diện không đổi.

**Sửa vòng 2 (Task 13, sau review lần 2):**
**Quyết định:** Chuỗi `reword` + chỉ `fixup`: git không mở editor ở cuối chuỗi (fixup giữ thông điệp nguyên văn) nên thông điệp reword gắn vào chính commit đầu chuỗi; chỉ khi chuỗi có `squash` mới gắn vào commit cuối chuỗi. `reword` + `squash` để trống: dựng thông điệp gộp = thông điệp reword mới + thông điệp gốc của các commit squash (không bỏ mất thông điệp commit squash); thông điệp squash tùy chỉnh (cái cuối cùng) thay toàn bộ — **Lý do:** tránh âm thầm mất reword/thông điệp.
**Quyết định:** Thư mục `<git-dir>/sourcehub-rebase/` được gắn với đúng rebase đã tạo ra nó (tệp `binding` = `orig-head` + `onto` của `rebase-merge`); Continue/Skip chỉ bật editor khi rebase đang chạy khớp binding, nếu không thì xóa thư mục. Ngoài ra thư mục bị xóa ở đầu mọi thao tác merge/rebase/cherry-pick/revert/reset do app bắt đầu (`idle()` khi không có thao tác dở) — **Lý do:** rebase bị hủy/kết thúc bằng terminal hoặc app crash để lại thư mục, và rebase thường sau đó từng bị `editor.sh` cũ ghi đè thông điệp.
**Quyết định:** Sửa lại khẳng định sai ở vòng 1 về hook: khi hook `commit-msg` từ chối reword, git đã tạo commit với thông điệp cũ rồi dừng (có tệp `amend`, lệnh cuối là `reword`) và KHÔNG mở lại editor khi `--continue`. Giờ (1) lúc bắt đầu hoặc Continue, nếu dừng đúng trạng thái đó thì trả lỗi `rebase_hook_failed` kèm stderr của hook (UI hiện toast lỗi, banner vẫn hiện vì App phát `repo:changed`); (2) trước `rebase --continue`, nếu dừng ở reword có tệp `.msg` mà thông điệp HEAD khác thì chạy `git commit --amend -F <msg>` (hook chạy lại; lỗi được trả về, không nuốt) — **Lý do:** không để reword mất âm thầm. Chỉ nhận diện cho `reword`: git không chạy `commit-msg` cho commit squash/fixup, còn squash dừng vì xung đột cũng có tệp `amend` nên nhận nhầm sẽ amend sai commit.
**Kiểm thử bổ sung:** `TestInteractiveRebaseRewordThenFixups`, `...RewordSquashEmptyCustomKeepsBothMessages`, `...StaleTmpDirDoesNotHijackPlainRebase`, `...HookFailureSurfacesAndContinueAppliesMessage`, `...EditStopIsNotAHookFailure`; `...RefusesDirtyWithAutoStashConfig` giờ cũng khẳng định nhánh `mid` không bị `rebase.updateRefs` kéo đi (`...IgnoresUpdateRefsConfig`).

**Sửa vòng 3 (Task 13):**
**Quyết định:** Nhận diện reword bị hook từ chối không còn dựa vào tệp `amend` (git chỉ ghi tệp này khi pick là fast-forward) mà dựa vào chính trạng thái: lệnh cuối là `reword`, không có xung đột, và HEAD có đúng tác giả + ngày tác giả + thông điệp của commit gốc (bản sao có thông điệp cũ). Không dùng "index == HEAD" — **Lý do:** xung đột được giải quyết thành đúng nội dung HEAD sẽ bị nhận nhầm và amend vào commit trước. Khi nhận diện được: Start/Continue trả `rebase_hook_failed` kèm stderr của hook, Continue chạy `git commit --amend --cleanup=strip -F <msg>` (hook chạy lại, lỗi được trả về, rebase vẫn dừng) rồi mới `rebase --continue`. Vì chỉ nhận diện khi HEAD còn thông điệp gốc nên thông điệp người dùng tự amend trong lúc dừng không bị ghi đè.
**Quyết định:** `--cleanup=strip` ở bước thử lại (`-F`) để dòng `#` bị xóa giống đường editor — **Lý do:** hai đường phải cho cùng kết quả (test so sánh).
**Đảm bảo hiện tại (sửa lại câu "không để reword mất âm thầm"):** với reword bị hook `commit-msg` từ chối, rebase luôn dừng và báo `rebase_hook_failed`, không bao giờ kết thúc mà bỏ mất thông điệp; khi hook hết từ chối, Continue áp thông điệp. Không đảm bảo cho: squash/fixup (git không chạy `commit-msg`), và người dùng tự amend rồi Continue (giữ bản của người dùng).
**Kiểm thử bổ sung:** `TestInteractiveRebaseHookRejectsNonFastForwardReword`, `...HookFailureAfterDropNeverFinishesSilently`, `...HookStopNotMistakenForResolvedConflict`, `...HookStopKeepsHandAmendedMessage`, `...HookRetryUsesSameCleanupAsEditor`, `TestBoundRebaseEnvDropsMismatchedFolderDuringPlainRebase` (cùng test hook FF cũ vẫn xanh).

### Sửa theo Codex vòng 4 — backend

**P0-1 Bỏ thay đổi kiểm tra ngoài hàng đợi ghi.**
**Quyết định:** Thêm interface tùy chọn `vcs.CheckedDiscarder` (`DiscardChecked(ctx, changes, verify)`) cho Git và SVN: hàm `verify` (so lại status + fingerprint) chạy là việc ĐẦU TIÊN bên trong cùng job của hàng đợi ghi với lệnh discard; `App.DiscardChecked` truyền nó xuống. Repo không có interface (bản giả trong test) vẫn dùng đường cũ verify-rồi-Discard — **Lý do:** trước đây verify chạy trước khi vào hàng đợi nên một thao tác ghi đã xếp hàng có thể đổi mục tiêu ngay giữa verify và discard. Test xác định: giữ hàng đợi bằng một job, job đó đổi tệp, discard phải từ chối (`TestDiscardCheckedVerifiesInsideQueue` ở git và svn).

**P0-2 Fingerprint đầy đủ, đóng khi không chắc.**
**Quyết định:** Bỏ lối tắt size+mtime cho tệp > 8 MB và bỏ mtime khỏi fingerprint thư mục; mọi tệp/cây được băm nội dung đầy đủ theo luồng (SHA-256) và có hủy theo `ctx`. Mục không đọc được → `fingerprint_failed`; thư mục vượt `fingerprintDirMax` (nay 200000, biến để test chỉnh) → lỗi mới `fingerprint_limit` thay vì gắn ":truncated" rồi coi là thành công; lỗi duyệt không còn bị trộn vào hash; `Readlink` lỗi cũng là lỗi — **Lý do:** fingerprint yếu cho phép xóa nội dung đã bị đổi sau khi người dùng xác nhận. Đánh đổi: thư mục rất lớn (>200k mục) bị từ chối thay vì xóa mù; có thể chậm hơn với tệp lớn. Mã lỗi mới có vi + en. Test: sửa cùng kích thước với mtime phục hồi (tệp 9 MB và tệp trong thư mục), thay đổi vượt giới hạn (giới hạn được hạ trong test), hủy ngữ cảnh.

**P1-5 Tra cứu revision SVN và điều hướng.**
**Quyết định:** Tìm theo revision dùng `svn log -r N:N URL@HEAD` (fallback peg = revision của WC), không còn `N:1` nên không trả revision cũ hơn; trang 2 (`skip>0`) trả rỗng; revision không thuộc lịch sử WC (không chạm đường dẫn, ngoài lịch sử, vượt HEAD) trả lỗi riêng `svn_rev_not_in_history` (vi+en), khác lỗi thật (mạng/xác thực) và khác nhập sai (`svn_invalid_revision`) — **Lý do:** kết quả cũ nhầm một revision khác là kết quả đúng.
**Quyết định (UX):** Duyệt repo ("Xem log") và đồ thị revision không còn đi qua History của WC nữa mà mở hộp thoại mới "Revision rN" (`RevisionInfoDialog`) đọc revision từ chính repository (`svn log -v -r N ROOT@N`, binding mới `SVNRevisionInfo`, tái dùng parser log), hiển thị tác giả/ngày/thông điệp và các đường dẫn đổi, mờ những đường dẫn ngoài đường dẫn đang xem; nút "Xem trong Lịch sử" vẫn có và nếu revision không thuộc lịch sử thì thấy lỗi rõ ràng. Revision không tồn tại → `svn_revision_not_found` — **Lý do:** đơn giản nhất mà đúng với mọi nhánh/đường dẫn ngoài WC, không cần thêm panel lọc History theo URL. Cập nhật e2e `svn-browser.spec.ts` theo hành vi mới.
**Test thật với SVN:** `TestRevisionSearchExact` (revision của nhánh ngoài WC, vượt HEAD, trang 2, nhập sai), `TestRevisionInfoOutsideWorkingCopyURL`.

**P2-13 Bộ lọc tìm kiếm SVN.**
**Quyết định:** Giữ nguyên các kiểu "message"/"author" trong UI và cài lọc thật: `svn log --search` vẫn chạy ở server (khớp mọi trường), rồi lọc lại các mục đã parse theo đúng trường (không phân biệt hoa thường) TRƯỚC khi đếm vào trang, nên phân trang theo số mục khớp vẫn đúng — **Lý do:** server không phân biệt trường. Test `TestLogSearchFieldFilters` (author-only vs message-only, trang 1/2).

**P1-8 repoID phân biệt chữ hoa/thường theo hệ tệp.**
**Quyết định:** Gói `fsx` có `PathKey`/`SamePath`: Windows luôn không phân biệt hoa thường; hệ khác dò thể tích bằng cách `Lstat` đường dẫn đảo hoa/thường (cùng file → không phân biệt; không có/khác file → phân biệt; không dò được thì darwin = không phân biệt, còn lại = phân biệt). `repoID`, danh sách tab, danh sách gần đây (`settings.Touch`) và lựa chọn kind đã lưu đều dùng chung, thay cho `ToLower`/`EqualFold` — **Lý do:** trên ổ phân biệt hoa thường (Linux, APFS case-sensitive) hai repo `Foo` và `foo` bị gộp thành một. Hàm dò là biến `fsx.CaseInsensitive` để test mô phỏng cả hai kiểu ổ trên Windows.

**Kiểm thử:** Go: toàn bộ `go build/vet/test ./...` và `GOOS=darwin GOARCH=arm64 go vet ./...`; test mới ở `internal/app`, `internal/vcs/{git,svn}`, `internal/fsx`, `internal/settings`. Frontend: `npm run check`, `npm test`, Playwright `--grep-invert perf` (cổng 5238).
**Chưa kiểm chứng:** hành vi dò hoa/thường trên macOS/Linux thật (chỉ giả lập bằng biến); `svn log --search` với máy chủ svn:// hoặc http (chỉ file://); hiệu năng băm đầy đủ thư mục hàng trăm nghìn mục.

**Sửa vòng 1 (Codex 4 backend, sau review):**
**Quyết định:** `Fingerprints` có bản mới `FingerprintsCancelable(id, paths, token)` + `FingerprintsCancel(token)` (chữ ký cũ giữ nguyên, nay cũng có giới hạn 2 phút); UI hiện thông báo "Đang kiểm tra…" và nhấn Esc để hủy trong lúc băm. Lần băm lại trong job hàng đợi cũng bị giới hạn cùng thời gian, quá hạn → lỗi `fingerprint_timeout` (vi+en) — **Lý do:** trước đây chỉ `a.root` hoặc `writeTimeout` 5 phút giới hạn, chặn mọi thao tác ghi.
**Quyết định:** Hàng submodule (thư mục có `.git`) được lấy dấu bằng gitlink ghi trong repo cha + HEAD của submodule + digest `status --porcelain=v2` của nó, không băm cả worktree — **Lý do:** discard chỉ reset gitlink; băm cả cây chậm hoặc dính `fingerprint_limit` vô ích.
**Quyết định:** Thư mục SVN chưa version vượt giới hạn: giữ từ chối và đổi thông báo `fingerprint_limit` thành hướng dẫn trung thực (xóa thủ công bằng lệnh "Mở trong File Explorer" của repo rồi làm mới) — **Lý do:** lựa chọn đơn giản nhất mà đúng; mở rộng thư mục thành các mục con cần đổi mô hình danh sách SVN.
**Quyết định:** `DiscardChecked` của App từ chối (`unsupported`) khi repo không cài `CheckedDiscarder` (đóng khi không chắc); thêm khẳng định biên dịch `var _ vcs.CheckedDiscarder` cho Git và SVN; bản giả trong test cài hook.
**Quyết định:** `normPath` ở frontend chỉ gập chữ hoa/thường trên Windows (cùng quy tắc với `fsx.PathKey` ở backend) — **Lý do:** ổ phân biệt hoa/thường không còn gộp nhầm hai tab.
**Quyết định:** Hộp thoại Revision: thêm vào danh sách `openDialogs` (phím tắt toàn cục không còn chạy phía sau; e2e Ctrl+W giữ nguyên tab), dùng `withAuthRetry`, có token và hủy khi đóng, `RevisionInfo` giới hạn 5000 đường dẫn (+ ghi chú "+N") và so tiền tố theo ranh giới thư mục; URL ngoài repository không có đường dẫn nào "trong vùng chọn".
**Kiểm thử bổ sung:** `TestFingerprintGitlinkIgnoresWorktreeSize`, `TestFingerprintDeadlineIsClearError`, `TestDiscardCheckedRefusesRepoWithoutCheckedHook`, `TestRevisionInfoSelectionBoundaries`, vitest normPath trên linux, e2e Ctrl+W sau hộp thoại Revision.

**Giới hạn đã biết (Task 13, tồn đọng sau review):**
- Nếu hai commit liên tiếp có tác giả, ngày tác giả và thông điệp giống hệt từng byte, một reword đã được giải quyết xung đột có thể trông giống một lần dừng do hook; khi đó Continue sẽ amend commit trước đó. Không mất nội dung, nhưng ranh giới giữa hai commit bị gộp.
- Bước thử lại sau khi hook từ chối luôn ép `--cleanup=strip`, bất kể cấu hình `commit.cleanup` của người dùng (để đường `-F` cho cùng kết quả với đường editor).

### Sửa sau review toàn nhánh

**Quyết định:** `host.modalOpen()` lấy từ MỘT danh sách các store hộp thoại trong `App.svelte`, nay có thêm `fileDialog` (Task 10) và `extras.dialog` (Task 14) — **Lý do:** khi hộp thoại Update-to-revision, Move/Remove, Add worktree, Remote add/edit/rename, LFS track đang mở, phím tắt toàn cục (Ctrl+W, Ctrl+Shift+S, F5, bảng lệnh, Alt-menu; MenuBar dùng cùng cổng) vẫn chạy bên dưới; danh sách dữ liệu giúp lần merge sau không bỏ sót. Có e2e cho cả hai hộp thoại (Ctrl+Shift+S không gọi Stage; Ctrl+W không đóng tab).
**Quyết định:** Bảo mật clone: bỏ `GIT_ALLOW_PROTOCOL=…:file` (biến này ghi đè `protocol.file.allow=user` và áp dụng cả cho submodule, kiểu CVE-2022-39253) và dùng một hàm chung `protocolArgs` (`internal/vcs/git/protocols.go`) cho clone và `submodule update`: `-c protocol.allow=never` + https/http/ssh/git `always`; riêng clone thêm `protocol.file.allow=user` (clone thư mục/URL file:// do người dùng gõ vẫn chạy, còn submodule bị git đặt `GIT_PROTOCOL_FROM_USER=0` nên file bị từ chối); `ext::` luôn bị từ chối — **Lý do:** `.gitmodules` độc hại không được kéo đường dẫn cục bộ bất kỳ. `execx.Runner` có thêm trường `Unset`, và cả hai lệnh bỏ `GIT_ALLOW_PROTOCOL` kế thừa từ môi trường người dùng — **Lý do:** biến này thắng cấu hình và có thể bật lại file. Test: `TestCloneRecursiveRefusesFileSubmodules` (kể cả khi môi trường đặt `GIT_ALLOW_PROTOCOL` có file), `TestProtocolArgsRefuseExt`; fixture `TestCloneRecursiveSubmodules` dùng hook `fileProtocolOverride`.
**Quyết định:** `mapRemoteErr`/`mapWorktreeErr` che `user:password@` trong URL ở mọi văn bản lỗi (kể cả phần `detail` của lỗi đã ánh xạ và nhánh dự phòng) qua `redactErr/redactText` — **Lý do:** stderr của git có thể chứa URL kèm thông tin đăng nhập. Test `TestRedactErrInRemoteAndWorktreeFallback`.
**Quyết định:** `LFS Pull` có `noOperation()` (lệnh) và `refuseDuringOperation` (hàm); menu chuột phải của remote/worktree/submodule/LFS bị vô hiệu theo cùng điều kiện với lệnh (đang có mutation, đang chạy op dài, merge/rebase dừng) — **Lý do:** khi merge đang dừng, LFS pull ghi đè tệp làm việc; menu và lệnh phải nhất quán.
**Quyết định:** `ContextMenu.svelte` khóa mục theo chỉ số thay vì nhãn — **Lý do:** nhãn trùng làm Svelte lỗi khóa trùng.
**Đã chạy:** xem báo cáo `final-fix-report.md`; không đổi ảnh nền (baseline) hình ảnh.
**Quyết định:** `protocolArgs` ghim tường minh `protocol.file.allow=never` cho `submodule update` và `protocol.ext.allow=never` cho cả clone lẫn submodule update — **Lý do:** `protocol.allow=never` một mình khiến git quay về cấu hình của người dùng (`protocol.file.allow=always` trong gitconfig toàn cục hoặc `GIT_CONFIG_PARAMETERS`, cách né CVE phổ biến), bật lại file/ext cho submodule độc hại; trước đây biến môi trường allowlist thắng mọi cấu hình. Test `TestSubmoduleUpdateIgnoresUserConfigAllowingFile` (global + params).

### Sửa theo Codex vòng 4 — trải nghiệm

- **P1-4 Xem lại trước commit bị cũ.** `CommitReview` nhận `generation` (mỗi snapshot status mới tăng một số) và `stale`; diff được tải lại khi index đổi, nút Commit bị khóa đến khi diff của đúng snapshot hiện tại đã tải xong (và status không cũ/lỗi). **Quyết định:** dùng số thế hệ theo danh tính đối tượng status thay vì so sánh nội dung — **Lý do:** line-staging đổi nội dung index mà danh sách tệp giữ nguyên, nên chỉ so danh sách sẽ bỏ sót.
- **P1-4 Amend.** Khi amend, hộp thoại liệt kê hai nhóm có nhãn: "Đã stage (sẽ thêm vào commit)" và "Thay đổi sẵn có trong commit {hash}" (qua `CommitFiles(HEAD)` và `FileDiff` với `commit: HEAD`). **Lý do:** trước đây chỉ thấy phần staged nên người dùng tưởng amend chỉ chứa phần đó.
- **P1-6 Merge editor.** Khi tệp trên đĩa không có dấu xung đột đọc được (đã sửa tay, hoặc dấu không cân) và khác bản gộp sinh ra, kết quả bắt đầu từ tệp trên đĩa; nút "Tạo lại bản gộp từ hai bên" cho phép chọn bản gộp (có xác nhận nếu đã sửa). Kiểm tra nội dung cũ khi lưu giữ nguyên. **Quyết định:** mặc định bảo toàn tệp trên đĩa — **Lý do:** Lưu không được âm thầm ghi đè công sức giải quyết thủ công.
- **P1-9 ID trùng + trạng thái.** `commitOptionId` nhận `scope` (`$props.id()` của từng view) nên History và File history không còn trùng id; hàng trong hộp thoại xem lại có `aria-label` từ `fileAccessibleName` (tên + trạng thái + thư mục) và nhóm khi amend.
- **P2-11 ImageDiff.** `dims`/`failed` được đặt lại (`$effect.pre`) mỗi khi URL ảnh đổi; lỗi giải mã không còn "dính" và kích thước không còn của tệp trước.
- **P2-12 Chọn dòng.** `computeHunks` chuyển sang worker diff sẵn có (`hunksAsync`, ngân sách 1 giây thay vì 200 ms trên luồng UI). Nếu không tính được (quá lớn/không có worker) hiện ghi chú đã dịch "Không thể chọn từng dòng…" thay vì im lặng. **Lý do:** tránh treo UI với tệp lớn.
- **Kiểm thử:** vitest (labels scope), `e2e/codex4-ux.spec.ts` (7 ca: review tải lại + tên trạng thái, amend, id không trùng với History+File history, ảnh lỗi→hợp lệ/khác kích thước, merge không dấu / dấu không cân / tạo lại) và vitest cho hunksAsync (không worker → null, không tính trên luồng UI). dev-mock thêm `__workingOverride`, `__imgOverride`, `__mockEmit`.
- **Chưa kiểm chứng:** `go test ./...` của internal/vcs/git và svn bị timeout khi chạy song song với e2e (không đổi mã Go).

### Theme mới (Codex vòng 4)

Người dùng phàn nàn theme "khó nhìn, không đẹp, nhất là theme sáng"; Codex chấm hình ảnh 6.0 (tối 6.5, sáng 5.5): theme sáng là các tấm gần trắng phẳng trong một khung màu be nặng, theme tối thì khung và nội dung quá sát nhau.

**Ý tưởng bảng màu:** một khung yên tĩnh bao quanh MỘT vùng làm việc nổi lên. Ba mặt phẳng theo giá trị: `chrome` (thanh tiêu đề + tab) → `surface-0` (toolbar + sidebar) → `surface-1` (thẻ làm việc: danh sách, diff, ô nhập). Thẻ làm việc có viền mảnh + bóng nhẹ + bo góc trên-trái, nên viền thẻ gánh phân cấp thay cho một dải màu đậm.
- **Sáng:** "giấy" gần trung tính (hue ~60°, độ bão hòa ~1%): bỏ hẳn màu be của vòng 3 nhưng không quay lại xám-xanh lạnh của vòng 2. Khung chỉ thấp hơn thẻ ~1.08:1, viền nhạt hơn (#e2e1dd), bóng dùng màu trung tính.
- **Tối:** graphite; theo hướng Codex `chrome` #14171c (trước #0e1014) để khung không còn là một dải đen riêng; thẻ làm việc #1e2228 là mặt sáng nhất.
- Một màu nhấn (xanh) cho điều hướng/tiêu điểm/chọn; đỏ/xanh lá chỉ dùng cho ý nghĩa thay đổi.

**Bảng token chính** (tỷ lệ tương phản WCAG 2.x; chữ ≥ 4.5, viền điều khiển/tiêu điểm ≥ 3):

| Token | Tối | Sáng | Ghi chú (tối / sáng) |
|---|---|---|---|
| chrome | #14171c (trước #0e1014) | #ececea (trước #e6e4de) | text 14.61 / 14.11; muted 7.21 / 5.75 |
| surface-0 | #171a1f (trước #14171c) | #f4f4f2 (trước #f0efea) | text 14.18 / 15.16; muted 7.01 / 6.18 |
| surface-1 | #1e2228 (trước #1c2026) | #fdfdfc (trước #fcfcfa) | text 12.99 / 16.40; muted 6.42 / 6.69 |
| surface-2 | #22272e | #f8f8f6 | text 12.22 / 15.70; muted 6.03 / 6.40 |
| surface-3 | #2b313a | #e7e7e4 | text 10.65 / 13.47; muted 5.26 / 5.49 |
| surface-raised | #252a31 | #ffffff | text 11.74 / 16.69; muted 5.80 / 6.81 |
| hover | #262c34 | #e9e9e6 | text 11.44 / 13.72; muted 5.65 / 5.59 |
| selection | #243a5e | #e2eafb | selection-text 10.15 / 13.83; muted 4.58 / 5.64 |
| border | #2f363f | #e2e1dd (trước #dcd9d2) | so với surface-1: 1.31 / 1.29 (phân tách, không phải chữ) |
| border-strong | #687486 | #7d7b75 | trên surface-1: 3.37 / 4.16; surface-0: 3.68 / 3.84 |
| focus-ring = accent | #7ba6f7 | #2b5bd0 | thấp nhất (trên selection): 4.69 / 4.96 |
| text / text-muted | #e4e8ee / #9ba5b4 | #1c1e22 / #5c5b56 | — |
| diff-add-line / del-line | #1a2c22 / #301f25 | #e6f4ea / #fdeced | text 11.96, 12.66 / 14.70, 14.62 |
| diff-gutter | #1b1f24 | #f8f8f6 | muted 6.65 / 6.40 |
| Bậc mặt phẳng | chrome/s1 1.12, s0/s1 1.09 | chrome/s1 1.16, s0/s1 1.08 | mô tả phân cấp, không phải chuẩn chữ |

Ma trận đầy đủ (scratch `contrast2.mjs`) và `e2e/contrast.spec.ts` (cả hai theme, gồm cả màu làn đồ thị commit): **0 cặp dưới ngưỡng**.

**Thay đổi thành phần:**
- `app.css`: viết lại chú thích hệ token; `.panel-head` 36px (chứa được control 30px); thêm `.seg-track/.seg` dùng chung (track 30px, segment 26px) — xóa hai bản sao trong `DiffView` và `ImageDiff`; thêm `.btn-primary/.btn-secondary` toàn cục (32px).
- Chữ: CodeMirror (diff, merge, blame) 12px → **13px**; tiêu đề hunk 11px → 12px; nhãn bảng lệnh 11px → 12px.
- `DiffView`: dải "Trước/Sau" nằm trên mặt nội dung, chỉ còn một đường mờ — bỏ đường viền đôi liền kề với dải tiêu đề.
- `History`: hàng tìm kiếm + tiêu đề cột thành một khối `surface-2` với MỘT đường phân cách (trước là hai dải hai viền); ô tìm/chọn 28px.
- `MergeEditor`: control 28px; hàng 1 = tệp + chọn tệp xung đột | nhóm "cả tệp" (Dùng tệp ours/theirs, có `role=group`) | tải lại | Lưu; hàng 2 = điều hướng xung đột + vị trí | các lựa chọn cho xung đột hiện tại (có chấm màu ours/theirs) | cảnh báo; cả hai hàng xuống dòng có trật tự. Tiêu đề ba ô nằm trên mặt nội dung.
- `FileList`: hàng thụt vào 4px, bo góc 6px (thoáng hơn); lựa chọn = nền, tiêu điểm bàn phím = vạch nhấn 2px duy nhất (chỉ khi danh sách có tiêu điểm); nút hành động của hàng đã chọn luôn hiện.
- `Sidebar`: mục điều hướng 30px, khoảng cách nhóm 12px; hàng đã chọn (stash) dùng cùng vạch nhấn 2px như mục điều hướng; không thêm nền/viền theo cấp cây.
- `CommandPalette`: ô tìm là một field bo 8px nằm trong lề 8px, tiêu điểm là vòng 2px **bên trong** field (không còn khung chữ nhật chạm viền hộp thoại); lề danh sách và chân hộp thoại đồng bộ.
- `AboutDialog` dùng nút `.btn-secondary/.btn-primary` như các hộp thoại khác, lề `p-5`; `InteractiveRebaseDialog`: nút di chuyển 26px, tay nắm 24×28, hàng thoáng hơn.
- `ImageDiff`: ô bàn cờ chỉ vẽ sau chính ảnh (không phủ cả vùng), ô 6px và độ tương phản bằng ~nửa bậc surface-3; nhãn Trước/Sau giữ nguyên.

**Quyết định:** Không dùng nguyên giá trị be của Codex cho theme sáng (#f0efea/#f6f5f1) mà giữ đúng quan hệ (khung sáng hơn trước, cách thẻ ~1.06–1.08) với sắc độ gần trung tính — **Lý do:** người dùng nói rõ theme sáng "không đẹp", và màu be là thứ chiếm nhiều diện tích nhất; Codex vòng 3 lại chê xám-xanh lạnh, nên chọn trung tính hơi ấm.
**Quyết định:** Giữ hàng danh sách 28px (không lên 30px), tạo độ thoáng bằng thụt lề + bo góc — **Lý do:** chiều cao hàng gắn với danh sách ảo hóa và các bài đo hiệu năng; đổi nó là rủi ro không cần thiết.
**Quyết định:** Cập nhật toàn bộ 12 ảnh nền (`--update-snapshots=all`, không chỉ 5 ảnh vượt ngưỡng) sau khi xem ảnh mới — **Lý do:** ảnh nền phải phản ánh theme mới; để ảnh cũ nằm trong dung sai sẽ làm lần so sánh sau lệch.

**Sửa nhỏ kèm theo:**
- `file-views.svelte.ts`: `fileViews.focus[repoId] ??= {}` thành câu lệnh rồi đọc lại; `git-extras.svelte.ts` cũng có cùng mẫu `ok() && (x[id] = v)` → đổi thành `if`. Console e2e không còn cảnh báo `assignment_value_stale` (kiểm bằng script Playwright: 3 cảnh báo trước → 0).
- `CommitReview`: số "N tệp sẽ được commit" đếm staged + HEAD (amend), một đường dẫn có ở cả hai nhóm chỉ tính một lần; khi amend, "đã tươi" còn đòi danh sách HEAD được tải cho đúng `generation` hiện tại.
- `MergeEditor`: `forceGenerated` được tiêu thụ ngay khi bắt đầu một lần tải (truyền vào `build`), nên lần tải kết thúc bằng lỗi/tệp nhị phân/đổi tệp không còn để cờ sót lại cho lần tải sau.
- Vitest mới `line-diff-worker.test.ts`: nạp module worker thật với `self` giả, so hunks worker trả về với `hunks()` đồng bộ trên 9 mẫu (sửa một dòng, chèn, xóa, tệp mới/xóa, không xuống dòng cuối, giống hệt, nhiều hunk xa nhau, khối di chuyển).

**Kiểm thử:** `go build/vet` + `GOOS=darwin go vet` xanh; `npm run check` 0 lỗi; vitest 47 tệp / 420 test xanh; Playwright (trừ perf) xanh sau khi cập nhật ảnh nền. Ảnh trước/sau, kể cả tiếng Việt ở 125%/150% (deviceScaleFactor, cửa sổ vật lý 1600×1000): xem báo cáo `codex4-c-report.md`.
**Chưa kiểm chứng:** chưa xem trên WebView2 đóng gói và màn hình DPI thật; độ "đẹp" vẫn cần người dùng duyệt.

### Codex vòng 5 (vòng cuối) — 7.5/10

**Thay đổi:**
- `internal/execx/queue.go`: panic trong một job của hàng đợi giờ được trả về cho người gọi thành lỗi `internal` (có log stack) và không làm chết worker. Test: `TestQueuePanicIsErrorAndWorkerSurvives`.
- `RevGraph.svelte`: `id` của ô chọn giới hạn sinh bằng `$props.id()`, nên mỗi tab có một id riêng.
- `CommandPalette.svelte`: ô tìm kiếm có thêm outline trong suốt. Ở chế độ High Contrast của Windows, `box-shadow` bị bỏ, khi đó outline này hiện ra làm viền focus.
- README viết lại: danh sách đầy đủ tính năng, cách cài trên macOS (bản chưa ký số), bảng phím tắt.

**Quyết định:** dừng vòng lặp Codex ở vòng 5 dù chưa đạt 8.
**Lý do:** bạn đã đặt giới hạn tối đa 5 vòng. Những việc còn lại đã ghi ở mục "Việc còn mở" trong phần Tổng kết đầu file. Phần lớn trong đó là quyết định thiết kế (theme) hoặc cần máy thật để kiểm, chứ không phải lỗi hỏng dữ liệu.

**Quyết định:** vẫn sửa 2 lỗi nhỏ sau vòng 5.
**Lý do:** đây là lỗi thật, mỗi lỗi chỉ vài dòng và có test, nên không tính là một vòng sửa mới. Lỗi panic có thể làm sập cả app nên không nên để lại.


### Lần đầu chạy trên máy Mac thật (CI GitHub Actions)

Sau khi merge vào `main`, workflow macOS chạy lần đầu trên máy Mac thật của GitHub. Có ba trục trặc của CI cần sửa trước:
- Runner `macos-14` không còn được hỗ trợ, nên mình đổi sang `macos-latest`.
- `hdiutil` thỉnh thoảng báo "Resource busy". Mình thêm bước thử lại tối đa 5 lần. Nhân tiện, file `.dmg` giờ có sẵn lối tắt Applications để kéo thả cài đặt.
- Có lần GitHub hết máy macOS, nên mình chạy lại job.

Bản build universal và file `.dmg` đều tạo thành công. Bộ test Go chạy trên Mac (bước này chỉ để tham khảo, không chặn `.dmg`) tìm ra **2 lỗi thật** chỉ xảy ra trên macOS, cộng vài test viết sẵn theo kiểu Windows:

**Lỗi 1 — SVN hỏng với tên tệp có dấu.**
- **Nguyên nhân:** app chạy svn với `LC_ALL=C`. Trên macOS/Linux, svn khi đó coi mọi đường dẫn là ASCII, nên tên như `tệp mới.txt` báo lỗi `E000022 Can't convert string from native encoding to 'UTF-8'`. App mở từ Finder cũng không có biến `LANG`, nên người dùng thật sẽ gặp lỗi này.
- **Sửa:** trên macOS/Linux, bỏ `LC_ALL` và đặt `LC_CTYPE` sang UTF-8 (`en_US.UTF-8` trên macOS, `C.UTF-8` trên Linux). `LC_MESSAGES=C` được giữ để thông báo lỗi vẫn là tiếng Anh, vì app phân tích các thông báo này. Windows giữ nguyên như cũ.
- **Quyết định:** chọn `en_US.UTF-8` cho macOS. **Lý do:** macOS không có `C.UTF-8`, còn `en_US.UTF-8` luôn có sẵn.

**Lỗi 2 — Trình gộp xung đột SVN từ chối tệp khi working copy nằm sau symlink.**
- **Nguyên nhân:** svn trả về đường dẫn thật. Trên macOS, `/var` và `/tmp` thực chất là `/private/...`, nên các tệp `.mine` / `.rN` bị coi là "nằm ngoài repo".
- **Sửa:** chấp nhận thêm đường dẫn nằm dưới đường dẫn thật của thư mục gốc (sau khi giải symlink).

**Test viết theo kiểu Windows:** `C:\x` trên macOS là một tên tệp hợp lệ, không phải đường dẫn tuyệt đối. Các test này giờ chỉ kiểm tra trường hợp đó trên Windows.

Phần Git, theo dõi tệp, hàng đợi và GitHub đều qua hết test trên Mac ngay từ lần đầu.

**Kết quả:** sau khi sửa, toàn bộ test Go (Git, SVN, app, theo dõi tệp, GitHub…) đều qua trên máy Mac của GitHub. Riêng giao diện trên Mac thì vẫn cần bạn tự mở app lên thử.

### Đồng bộ icon file exe và logo thanh tiêu đề (yêu cầu thêm)

**Vấn đề:** bạn thấy icon của file exe khác với logo ở góc trên bên trái cửa sổ.
**Nguyên nhân:** cả hai cùng một thiết kế, nhưng ở cỡ 16–24px mình dùng một bản rút gọn chỉ còn chữ "S" trơn, bỏ vòng tròn "hub" ở giữa. Windows hiện icon exe ở cỡ 32–256px, tức là bản đầy đủ có vòng hub và hai chấm ở hai đầu, nên nhìn như hai icon khác nhau.
**Sửa:**
- Làm lại bản nhỏ (`build/icon/sourcehub-small.svg`) để giữ đủ các nét của bản lớn: chữ S, hai chấm ở hai đầu, và vòng hub trắng có chấm xanh ở giữa.
- Bản nhỏ mới dùng chung cho các khung 16/20/24px trong `build/windows/icon.ico` và cho logo trên thanh tiêu đề (`AppLogo.svelte`). Các khung 32–256px không đổi.
- Logo trên thanh tiêu đề tăng từ 16px lên 18px để dễ nhìn hơn.

**Quyết định:** vẫn giữ một bản nhỏ riêng thay vì thu nhỏ thẳng bản lớn.
**Lý do:** ở 16px, phần bóng sáng và viền mảnh của bản lớn sẽ thành vệt mờ. Bản nhỏ giữ nguyên hình dạng nhưng nét dày hơn một chút.

**Lưu ý:** nếu Explorer vẫn hiện icon cũ cho `SourceHub.exe`, đó là do Windows còn lưu icon cũ trong bộ nhớ đệm, chứ file exe đã mang icon mới. Có hai cách khắc phục: chép exe sang thư mục khác, hoặc chạy `ie4uinit.exe -show`.

### Icon mới "Confluence" (yêu cầu thêm)

**Vấn đề:** bạn thấy icon chữ "S" chưa đẹp và nhờ Codex làm phương án mới, tự chấm phải trên 8/10.

**Cách làm:**
- Codex vẽ SVG. Mình render ra ảnh ở các cỡ thật (16→256px, trên nền tối và nền sáng, ở 100% và 200%) rồi gửi lại cho Codex tự chấm theo ảnh, chứ không theo ý định lúc vẽ.
- Vòng 1 ra 2 phương án: một cái giống ký hiệu "fork" của GitHub, một cái bị rối.
- Vòng 2 ra 2 phương án tự chấm 8.3 và 8.2, nhưng bạn thấy chưa ổn.
- Mình yêu cầu sáng tạo hơn, bỏ kiểu "hình trắng trên nền xanh". Codex làm phương án C: lúc đầu tự chấm 8.7, xem ảnh render xong thì hạ còn 7.8, sửa lại thì đạt **8.6/10**. Bạn đã chốt bản này.

**Thiết kế:**
- Hai khối isometric: **xanh ngọc** và **cam đào** là hai dòng lịch sử (Git và SVN).
- Chỗ hai khối giao nhau là lớp **xanh bạc hà**, tức repository chung, cũng là cái "Hub".
- Nền là ô bo góc màu mực sẫm, có cạnh vát và vệt sáng nhẹ.

**Thay đổi:**
- `build/icon/sourcehub.svg` (bản lớn) và `sourcehub-small.svg` (bản 16–24px, giữ cùng các lớp và màu).
- `build/windows/icon.ico`, gồm 9 cỡ từ 16 đến 256px.
- `build/appicon.png` (1024px), từ đó Wails tạo icon cho macOS.
- `AppLogo.svelte` (logo trên thanh tiêu đề, màn hình chào, hộp thoại Giới thiệu) và favicon trong `index.html`.

**Đánh đổi đã biết:** ở 16px, icon này khó nhìn hơn chữ "S" cũ. Bảng màu cam/xanh ngọc cũng khác màu xanh dương của giao diện; đây là chủ ý để làm điểm nhấn.

---

## Không gian làm việc (console, explorer, quản lý project, bố cục kéo thả)

Bắt đầu: 2026-12-16. Nhánh: `feat/workspace` (23 commit từ `ec9fc7b`, 146 file, khoảng +17.7k / −0.5k dòng). Chưa push.
Thiết kế: [docs/superpowers/specs/2026-12-16-workspace-features-design.md](superpowers/specs/2026-12-16-workspace-features-design.md). Kế hoạch: [docs/superpowers/plans/2026-12-16-workspace-features.md](superpowers/plans/2026-12-16-workspace-features.md).

Bạn duyệt bản thiết kế rồi để mình làm tự động hết, chỉ kiểm tra ở cuối. Vì vậy mọi quyết định trong lúc làm đều do mình tự đưa ra; mỗi quyết định được ghi dưới đây kèm lý do và cái giá nếu quyết định đó sai, để bạn xem lại và yêu cầu đổi.

### Đã làm gì (nhìn từ phía người dùng)

**1. Console — `Ctrl+Shift+Y` (menu Xem ▸ Console)**
- Một khung ở dưới, chữ chạy liên tục khi lệnh đang chạy. Khi `svn update` hay `git pull`, bạn thấy từng tệp đang về.
- Mỗi lệnh là một khối: giờ, tên dự án, dòng lệnh rút gọn (đường dẫn trong repo được đổi thành tương đối), các dòng kết quả, cuối khối là ✓ "Xong sau 1.2 s" hoặc ✗ kèm mã thoát.
- Các dòng tệp (`U/A/D/C/G path` của svn; diffstat, `create mode`, `rename` của git) được tô màu theo loại. **Bấm vào một dòng tệp thì nhảy sang Explorer và chọn tệp đó** (kể cả khi khung Tệp đang bị ẩn hoặc một khung khác đang phóng to).
- Thanh công cụ: ô tìm, Xóa, Tự cuộn (tự tắt khi bạn cuộn lên, tự bật lại khi cuộn xuống cuối), "Hiện cả lệnh nền", và phạm vi "Dự án này" / "Tất cả".
- Mặc định chỉ hiện lệnh ghi và lệnh bạn tự bấm. Bộ đệm giữ 5000 dòng gần nhất cho cả app, nên đóng rồi mở lại khung không mất gì trong phiên.
- Khi chưa mở repo nào, `Ctrl+Shift+Y` hiện console ở dưới màn hình chào, để bạn xem được output của clone/checkout.

**2. Project explorer — `Ctrl+3` (menu Xem ▸ Duyệt tệp)**
- Hai khung kiểu SmartSVN: **Thư mục** (cây, có số tệp `(n)` và chấm nếu bên trong có thay đổi) và **Tệp** (bảng ảo hóa, gồm cả thư mục con).
- Cột: Tên (biểu tượng theo loại tệp), Trạng thái local, Trạng thái remote, Revision cuối, Thư mục tương đối; với SVN thêm Tác giả và Khóa. Sắp xếp và đổi độ rộng từng cột.
- Ô lọc tên, 8 nút bật/tắt theo trạng thái có số đếm (Không đổi, Đã sửa, Mới, Chưa theo dõi, Bị bỏ qua, Thiếu/Xóa, Xung đột, Đổi trên server), menu "Loại tệp". Bộ lọc, thư mục đang chọn và các thư mục đang mở được lưu riêng cho từng dự án.
- Nút **Làm mới remote**: Git so với kết quả fetch gần nhất (không gọi mạng); SVN chạy `svn status -u`, chỉ khi bạn bấm hoặc ngay sau fetch / pull / update / switch, không bao giờ tự chạy theo giờ.
- Bấm đúp: tệp có thay đổi thì mở diff; tệp không đổi thì mở bằng chương trình mặc định (có giới hạn an toàn, xem phần An toàn). Chuột phải có diff, lịch sử, blame, mở, hiện trong Explorer/Finder, thêm, xóa, đổi tên, ignore, hủy thay đổi, lock/unlock, thuộc tính.

**3. Quản lý project — `Ctrl+Shift+O` (Chuyển dự án…)**
- Menu **Xem ▸ Điều hướng dự án** chọn giữa **Tab** (mặc định, giống trước) và **Danh sách**.
- Kiểu Danh sách: thanh tab bị ẩn, thay bằng khung "Dự án" gồm ô tìm (không phân biệt dấu: gõ "thu vien" ra "thư viện"), cây nhóm → dự án, nút "+ Thêm dự án". Mỗi dòng có nhãn GIT/SVN, nhánh, chấm thay đổi, dấu đang mở.
- Kéo thả để đổi thứ tự hoặc chuyển nhóm (bàn phím: `Alt+↑/↓`, `F2` đổi tên). Tạo / đổi tên / xóa nhóm; xóa nhóm thì dự án về "Chưa phân loại".
- Dự án có thư mục không còn thì hiện mờ, với "Chọn lại thư mục…" và "Xóa khỏi danh sách".
- Kiểu Danh sách giữ tối đa **10 dự án chạy ngầm**; mở thêm thì dự án lâu không dùng nhất được đóng (vẫn còn trong danh sách), trừ dự án đang có thao tác chạy.
- `Ctrl+Shift+O` mở danh sách dự án trong bảng lệnh, dùng được ở cả hai kiểu.

**4. Bố cục kéo thả (dockview)**
- 9 khung: Dự án, Điều hướng repo, Thay đổi, Diff, Lịch sử, Chi tiết commit, Thư mục, Tệp, Console. Kéo tab của khung thả vào cạnh khung khác để chia đôi, hoặc vào giữa để gộp thành tab; kéo đường chia để đổi kích thước.
- **Xem ▸ Bố cục**: 3 mẫu (Cổ điển, Kiểu SmartSVN, Tập trung diff), các bố cục đã lưu, "Lưu bố cục hiện tại thành…" (trùng tên thì hỏi ghi đè), "Quản lý bố cục…" (áp dụng, đổi tên, xóa), "Khôi phục mặc định".
- **Xem ▸ Khung**: một ô tích cho mỗi khung trong 9 khung; bỏ tích để ẩn, tích lại thì khung **về đúng chỗ cũ** (nếu chỗ cũ không còn thì gắn vào cạnh phải). Cuối menu: "Hiện tất cả khung", "Khôi phục bố cục mặc định", "Phóng to khung / Khôi phục khung".
- **Bấm đúp vào tab** của khung để phóng to nhóm đó ra toàn vùng làm việc; bấm đúp lần nữa hoặc `Esc` để khôi phục.
- **`Delete` trên tab** đang focus thì ẩn khung (giống nút ✕ và giống bỏ tích trong Xem ▸ Khung).
- **`F6` / `Shift+F6`** chuyển focus vòng qua các khung. Bảng lệnh có "Di chuyển khung … tới…" cho người không dùng chuột.
- Bố cục đang dùng tự lưu 500 ms sau mỗi thay đổi vào file riêng `layouts.json` (cùng thư mục với `settings.json`). File hỏng thì được sao lưu thành `layouts.json.corrupt-*.bak` và app dùng bố cục Cổ điển kèm thông báo, không bao giờ để màn hình trắng.

### Thay đổi bạn sẽ thấy ngay: Lịch sử trong bố cục Cổ điển

Trong bố cục **Cổ điển**, **Lịch sử giờ là một tab cạnh Diff**, còn danh sách thay đổi vẫn hiện bên trái. Vì vậy khung Lịch sử **hẹp hơn trước khoảng 380 px**. Muốn rộng như cũ thì **bấm đúp vào tab Lịch sử để phóng to**. Chọn một tệp trong danh sách thay đổi sẽ tự đưa tab Diff lên trước.

**Lý do:** thiết kế (và review task 6) muốn Lịch sử nằm chung nhóm với danh sách thay đổi. Nhưng nhóm đó chỉ rộng 380 px, nên danh sách commit, chi tiết commit và các chế độ cần toàn chiều rộng (blame, đồ thị revision, trình duyệt repo, lịch sử tệp) sẽ bị ép vào 380 px. Cách khác là tự ẩn danh sách thay đổi khi mở Lịch sử, nhưng một app có khung kéo thả không nên tự ẩn khung sau lưng người dùng. Đặt Lịch sử vào nhóm rộng (cạnh Diff) là cách gần "giống hệt bố cục cũ" nhất mà một lưới cố định làm được.
**Nếu sai thì tốn:** Lịch sử hẹp hơn 380 px cho tới khi phóng to. Bạn có thể kéo khung đi chỗ khác rồi lưu thành bố cục của mình; muốn đổi mặc định thì chỉ cần sửa mẫu Cổ điển trong `layouts.ts`.

Tương tự, khi bấm `Ctrl+3` trong bố cục Cổ điển: Thư mục là tab cạnh Thay đổi, Tệp là tab cạnh Diff, nên nhìn giống cách chia `thư mục | tệp` của SmartSVN; `Ctrl+1` quay lại.

### An toàn

**Console che thông tin nhạy cảm trước khi hiện.**
- Mọi dòng, kể cả chính dòng lệnh, đi qua gói dùng chung `internal/redact`: che `user:pass@` trong URL, header `Authorization:`, `extraheader=`, `--password x` / `--password=x`, `bearer <token>`, token GitHub (`ghp_…`, `github_pat_…`), và mọi giá trị `…password…=…` (gồm `svn --config-option …password=` và `git -c …password=`).
- Khi làm gói này mình phát hiện regex cũ dừng ở dấu `@` đầu tiên, nên mật khẩu có chứa `@` bị lộ phần sau. Đã sửa: giờ lấy tới dấu `@` cuối cùng.
- **Lệnh liên quan tới mật khẩu không bao giờ được ghi output:** `git credential …` / `git credential-*` và `svn auth`. Console chỉ ghi dòng lệnh và dòng kết thúc, kể cả khi bạn tự chạy. Mật khẩu SVN truyền qua stdin nên không bao giờ xuất hiện.
- **Che trước rồi mới cắt.** Mỗi dòng bị cắt ở 4096 byte. Trước đây dòng bị cắt trước khi che, nên một URL có mật khẩu nằm đúng chỗ cắt có thể lộ một nửa (review cuối bắt được, có test tái hiện). Giờ dòng dài được che trước rồi mới cắt.
- Lý do mức chặt này: thiết kế ghi rõ "console làm lộ mật khẩu, token hoặc URL có thông tin đăng nhập" là hỏng, dù chức năng đúng. Che thừa (ví dụ một commit message có chữ `password=x`) chỉ ảnh hưởng phần hiển thị; che thiếu thì lộ.

**Lệnh mạng chạy ngầm chỉ ghi dòng lệnh và dòng kết thúc.** `svn status -u` tự chạy sau update, `svn log/cat/list URL` của lịch sử, blame, đồ thị, trình duyệt repo, và `git fetch` chạy ngầm không đổ output vào console. Lý do: trước khi sửa, chúng làm tràn bộ đệm 5000 dòng và đẩy mất output của lệnh bạn thật sự chạy.

**Mở tệp từ Explorer không bao giờ chạy code.**
- **Quyết định:** dùng **danh sách cho phép** đuôi tệp (ảnh, pdf, văn bản, docx/xlsx/pptx/odt…, dữ liệu như json/yaml/xml, mã nguồn thuần như ts/java/c/go/cs…), thay cho danh sách cấm. Đường dẫn được giải symlink (`EvalSymlinks`), phải nằm trong repo sau khi giải, phải là tệp thường, trên macOS/Linux không được có bit thực thi, và đuôi được xét theo **tệp đích thật**. Không mở: `.exe`, `.sh`, `.js`, `.py`, `.html`, tệp không có đuôi, và mọi đuôi khác.
- Tệp không qua được kiểm tra thì **được hiện trong thư mục** (Explorer/Finder) kèm thông báo giải thích, chứ không mở. Không giải được đường dẫn (ví dụ repo nằm sau junction trên Windows) cũng xử lý như vậy.
- **Không có `.doc`, `.xls`, `.ppt` cũ:** các định dạng này chứa macro, và tệp trong bản clone không có "Mark of the Web" nên Protected View của Office không chặn.
- **Lý do:** bản clone là nội dung không tin cậy; một cú bấm đúp không bao giờ được phép chạy nó. Danh sách cấm ban đầu bị review bắt là thiếu (symlink, bit thực thi, nhiều đuôi chạy được).
- **Nếu sai thì tốn:** vài loại tệp vô hại sẽ được hiện trong thư mục thay vì mở thẳng.

**`RevealProject` chỉ nhận thư mục.** Nút "Mở trong Explorer" của khung Dự án dùng được cả với dự án chưa mở, nên nó chỉ chấp nhận đường dẫn có trong danh sách và phải là thư mục đang tồn tại lúc bấm; một đường dẫn trỏ vào tệp bị từ chối, để không bao giờ "mở" nhầm một tệp chạy được.

**Đường dẫn Windows luôn được đặt trong ngoặc kép.** `explorer.exe` tách tham số ở dấu phẩy, nên thư mục tên `a,b` từng bị hiểu sai. Giờ cả "Hiện trong thư mục" (`explorer.exe /select,"…"`) và "Mở trong Explorer" (`explorer.exe "…"`) đều đặt đường dẫn trong ngoặc kép; "Mở bằng chương trình mặc định" gọi thẳng `ShellExecute`, không qua dòng lệnh.

### Quyết định (kèm lý do và cái giá nếu sai)

**Cách tổ chức công việc**

**W1 — Chạy ba luồng console / explorer / project song song trên ba git worktree, rồi merge.**
Lý do: ba tính năng độc lập, bạn muốn nhanh nhất. Xung đột ở các file dùng chung (`commands.ts`, i18n, dev-mock, capabilities) giải quyết lúc merge, như lần làm lộ trình. Bố cục (task 6–7) và phần viết tài liệu làm tuần tự sau khi merge.
Nếu sai thì tốn: thời gian merge.

**W2 — Lựa chọn Tab / Danh sách nằm ở menu Xem ▸ Điều hướng dự án, không ở "Cài đặt".**
Lý do: thiết kế ghi "Cài đặt", nhưng app chưa có hộp thoại Cài đặt; theme và ngôn ngữ cũng đang nằm ở menu Xem.
Nếu sai thì tốn: chuyển một submenu.

**W3 — Phần nối giữa các luồng làm lúc merge.** Lệnh "Làm mới remote" của explorer được đánh dấu là thao tác người dùng (để console hiện nó), và việc bấm dòng tệp trong console → chọn tệp trong explorer, đều được nối khi merge vào `feat/workspace`.
Lý do: console và explorer nằm trên hai nhánh song song, chưa thấy nhau.
Nếu sai thì tốn: một commit nối nhỏ lúc merge (đã làm: `fd9c179`), hoặc lệnh làm mới remote không hiện như thao tác người dùng.

**W4 — Commit merge và commit nối không review riêng, mà được review trong lần review toàn nhánh.**
Lý do: đó chỉ là merge cộng một đoạn nối nhỏ, đã có e2e.
Nếu sai thì tốn: lỗi bị phát hiện muộn hơn, ở review cuối (thực tế review cuối có tìm ra một lỗi ở đây: bấm dòng console không thấy kết quả khi khung đang phóng to; đã sửa).

**W5 — Review toàn nhánh chạy TRƯỚC khi viết tài liệu.**
Lý do: để tài liệu này mô tả đúng trạng thái sau khi sửa. Phần tài liệu chỉ đổi docs.
Nếu sai thì tốn: không có.

**W6 — Đợt sửa sau review cuối gồm cả 8 điểm nhỏ, không chỉ 2 điểm bắt buộc.**
Lý do: mỗi điểm nhỏ, hai điểm liên quan an toàn (cắt trước khi che, định dạng Office có macro), và bạn chỉ duyệt ở cuối nên không có dịp sửa sau.
Nếu sai thì tốn: đợt sửa lớn hơn, phải review lại nhiều hơn.

**Các điểm review nhỏ mà mình đưa vào vòng sửa (thay vì để lại)**

**W7 — Console (task 1): che dòng `password=`, không ghi output của `git credential`, che `svn --config-option …password=`.**
Lý do: ràng buộc chung bắt buộc console phải che mật khẩu/token, nên đây là lỗ hổng ràng buộc chứ không phải đánh bóng.
Nếu sai thì tốn: vài dòng code che thêm.

**W8 — Console (task 2): Tự cuộn phải tự tắt khi cuộn lên; đường dẫn đổi tên bị thừa `/` ở đầu; nút Xóa chạy đua với lịch sử đang tải.**
Lý do: bạn yêu cầu rõ một console chữ chạy liên tục, nên cuộn/theo dõi và xóa phải đúng.
Nếu sai thì tốn: diff sửa lớn hơn một chút.

**W9 — Explorer (task 4): giảm việc tính lại mỗi lần gõ phím với 10k tệp; bổ sung chỗ thiếu của hàm chọn tệp từ bên ngoài; giữ danh sách giả lập khớp backend.**
Lý do: ràng buộc "mượt với 10 000 tệp", và hàm chọn tệp là thứ console cần để nhảy sang explorer.
Nếu sai thì tốn: diff sửa lớn hơn.

**W10 — Project (task 5): các lần lưu chồng lên nhau sai thứ tự; loại repo bị xóa thành rỗng.**
Lý do: cả hai làm mất dữ liệu người dùng đã lưu, và sửa rẻ. (Cùng vòng này còn sửa hai lỗi lớn hơn: đóng bớt dự án làm mất trình gộp xung đột đang sửa dở, và `RevealProject` có thể chạy một tệp.)
Nếu sai thì tốn: diff lớn hơn một chút.

**W11 — Bố cục (task 6): lưu bố cục bị lệch; `layouts.json` hỏng thì mất âm thầm; minifier xóa thông báo bản quyền MIT của dockview.**
Lý do: mất dữ liệu và tuân thủ giấy phép. Giờ build giữ chú thích bản quyền (`legalComments: 'inline'`) và file hỏng được sao lưu.
Nếu sai thì tốn: diff nhỏ.

**W12 — Bố cục (task 7): bố cục đã sửa vẫn bị đánh dấu là đang dùng; đích di chuyển bị trùng; quy tắc tên khác giữa Svelte và Go.**
Lý do: lưu và nhận ra bố cục của mình là yêu cầu chính của bạn; sửa rẻ.
Nếu sai thì tốn: diff nhỏ.

**Console**

- **Gom dòng: tối đa một sự kiện mỗi 50 ms, mang tất cả dòng mới.** Lý do: giới hạn số lượng dòng mỗi sự kiện sẽ làm `svn update` 20k tệp trễ vài giây. Mọi việc nặng (che, phân loại, tìm repo) chạy ngoài luồng đọc output, để console không bao giờ làm chậm lệnh git/svn.
- **Bỏ qua hoàn toàn output của lệnh đọc nền** (`SetObserverFiltered`) thay vì cắt dòng rồi bỏ. Lý do: `git status -z` trên repo lớn ra hàng MB mỗi lần làm mới.
- **Phân loại ghi / mạng / đọc theo lệnh con của git/svn**, cộng cờ "người dùng" cho thao tác bấm tay (fetch, pull, update, clone, checkout…). Lý do: không phải sửa từng chỗ gọi lệnh trong `internal/vcs`.
- **Dòng stderr bắt đầu bằng `fatal:` / `error:` được tô đỏ.** Lý do: git in cả tiến độ lẫn lỗi ra stderr; không tách thì lỗi không nổi bật.
- **Phạm vi mặc định là "Dự án này"; dòng clone/checkout (chưa thuộc repo nào) vẫn hiện trong phạm vi này.** Lý do: thiết kế liệt kê "dự án hiện tại" trước, và không được giấu output clone.
- **Bấm dòng tệp chỉ chọn khi đường dẫn khớp duy nhất**, không đoán. Ví dụ `util.h` có ở hai thư mục thì hiện thông báo. Lý do: chọn nhầm tệp tệ hơn một thông báo. Snapshot cũ được nạp lại trước khi tìm (dòng `A` của update là tệp chưa có trong snapshot cũ), và tab của repo đó được kích hoạt.
- **Chỉ nút "Làm mới remote" là thao tác người dùng.** Làm mới remote tự động sau mỗi lần nạp hoặc sau pull/update không tính, nếu không chúng làm đầy chế độ xem mặc định.
- **Không có console ở màn hình chào thì đặt nó ở vùng dưới màn hình chào** (không cho dock vẽ đè lên). Lý do: thay đổi nhỏ nhất, không động vào quy tắc bố cục.

**Explorer**

- **Một hàm dựng snapshot chung cho Git và SVN**, giới hạn 200 000 mục, cắt sau khi sắp xếp nên không bao giờ có tệp mồ côi mất thư mục cha. Kích thước tệp chỉ đọc cho các mục được giữ lại.
- **Thư mục mới mà toàn bộ bên trong chưa theo dõi thì hiện là "Chưa theo dõi"**, để Git và SVN cho cùng một câu trả lời (Git không có mục cho thư mục).
- **SVN externals bị bỏ hẳn**, kể cả thư mục external. Trạng thái của nó trong working copy cha không có ý nghĩa, chỉ gây hiểu nhầm.
- **"Revision cuối" của Git lấy bằng một lần `git log --name-only` cho cả lô** đường dẫn đang hiện trên màn hình (lô ≤ 16 KB để dưới giới hạn dòng lệnh Windows), dừng sớm khi đã đủ, tối đa 20 s. Lý do: 500 tiến trình `log -1` mất vài giây trên Windows. Đường dẫn không có trong HEAD thì không có revision cuối.
- **Explorer không đi qua hàng đợi ghi.** Lý do: đây là lệnh đọc như `Status`; explorer không bao giờ phải chờ, hay làm chờ, một update/commit.
- **`svn status -u` có thời hạn 5 phút** (thay vì 60 s), hủy được từ giao diện. Lý do: repo lớn có thể vượt 60 s.
- **Nút "Đổi trên server" là phép HOẶC:** bật riêng nút này thì thấy đúng các tệp sắp về, như SmartSVN. Tệp chỉ có trên server hiện với trạng thái local "Chưa có ở đây".
- **"Thiếu/Xóa" gộp missing + deleted; "Đã sửa" gộp modified + renamed + replaced**, để đủ đúng 8 nút như thiết kế.
- **Số đếm trên nút** tính trong thư mục đang chọn, sau bộ lọc tên/loại nhưng bỏ qua các nút bật/tắt, để mỗi số cho biết bật nút đó sẽ thấy gì.
- **Ẩn "Cập nhật thư mục" (SVN).** Lý do: lệnh update hiện có không nhận đường dẫn; thiết kế cho phép ẩn khi không hỗ trợ.
- **Diff và Hủy thay đổi từ explorer chuyển sang màn Thay đổi** thay vì có bản code thứ hai. Lý do: giữ các kiểm tra an toàn của Hủy thay đổi ở một chỗ.
- **Tùy chọn explorer mỗi dự án tối đa 8 KB** (tính theo byte, để tên tiếng Việt không bị từ chối âm thầm). Danh sách thư mục đang mở bị bỏ trước khi gần chạm giới hạn.
- **Mã lỗi mới `over_limit`** cho các giới hạn của explorer, thay vì dùng chung `invalid_request`. Lý do: dùng chung thì thông báo của khung Dự án sẽ hiện chữ `{max}` thô.

**Quản lý project**

- **Mặc định vẫn là kiểu Tab**, để ai đang quen không bị đổi giao diện. Lần đầu, danh sách được điền từ Mở gần đây và các tab đang mở, vào "Chưa phân loại". Người đã xóa hết danh sách thì không bị điền lại.
- **Kiểm tra "thư mục còn không" chạy song song và tối đa 1.5 s**; ổ mạng treo thì coi như còn. Lý do: danh sách dự án không bao giờ được đứng vì một ổ mạng chết. `SaveProjects` không chạm đĩa; kiểm tra thật nằm ở lúc dùng (`RevealProject`).
- **Giới hạn 10 dự án chỉ áp dụng khi bạn tự mở thêm ở kiểu Danh sách**, không áp dụng cho tab khôi phục lúc khởi động hay kiểu Tab; đổi kiểu không bao giờ đóng gì. Dự án đang có thao tác (mạng hoặc ghi cục bộ) không bị đóng; nếu tất cả đều bận thì chấp nhận vượt 10. Không hiện thông báo khi đóng bớt (dự án vẫn trong danh sách, chỉ mất chấm đang mở).
- **"Xóa khỏi danh sách" cũng đóng repo nếu đang mở.** Lý do: ở kiểu Danh sách, repo mở mà không có trong danh sách chỉ tới được bằng `Ctrl+Tab`; không muốn có repo chạy ngầm vô hình. Không động gì tới đĩa.
- **Xóa nhóm không hỏi lại**, vì chỉ chuyển dự án về "Chưa phân loại".
- **`Ctrl+Tab` giữ nguyên như cũ (theo thứ tự tab)**, dù thiết kế §5.3 nhắc MRU. Lý do: bản giao việc yêu cầu "không đổi ý nghĩa". Bảng `Ctrl+Shift+O` thì xếp dự án đang mở lên đầu, gần dùng nhất trước.
- **"Chọn lại thư mục…" nhận cả thư mục con** (tự tìm gốc working copy), giữ tên, nhóm và vị trí của dự án.
- **Đổi tên ngay trong dòng**, "Chuyển tới nhóm" là các mục phẳng trong menu chuột phải. Lý do: app chưa có hộp thoại nhập chữ và menu chưa có submenu.

**Bố cục**

- **dockview-core 8.11.1 (MIT), ghim đúng phiên bản.** Bản ESM không kèm CSS, nên mình tách phần CSS cấu trúc (53 KB) vào `dockview-core.css`, **giữ thông báo bản quyền MIT**, bỏ các theme có sẵn và viết lại theme bằng token của app.
- **`F6` là lệnh của app, không dùng phím của dockview**, để bị chặn khi có hộp thoại như mọi phím tắt khác.
- **Nút ✕ trên tab chỉ cho chuột; bàn phím dùng `Delete` trên tab.** Lý do: tránh phần tử tương tác lồng trong `role=tab`.
- **Phóng to chỉ bằng bấm đúp tab hoặc Xem ▸ Khung ▸ Phóng to khung, không có phím tắt.** Lý do: phím tắt toàn cục đã khan hiếm. Menu chuột phải có sẵn của dockview không dùng vì nhãn cố định tiếng Anh.
- **`Esc` khôi phục nhóm đang phóng to, trừ khi đang gõ trong ô nhập, menu hay hộp thoại.**
- **Khung giữ kích thước khi đổi cỡ cửa sổ** (`proportionalLayout: false`), giống các thanh chia cũ.
- **Màn hình chào phủ lên dock** thay vì nằm trong dock, để bố cục không bị xáo trộn khi chưa mở repo.
- **Khung Dự án đi theo kiểu điều hướng:** luôn ẩn ở kiểu Tab; hiện khi chuyển sang Danh sách hoặc nạp mẫu ở kiểu Danh sách.
- **Kích thước console trong mẫu là chiều cao nội dung, không tính dải tab 32 px** (SmartSVN 180 px, Tập trung diff 120 px). Lý do: console tối thiểu 120 px nội dung; tính cả dải tab thì dockview sẽ ép lại.
- **Dấu chọn trong Xem ▸ Bố cục là "bố cục nạp gần nhất"**, không tắt mỗi lần kéo. Lý do: tắt theo mỗi lần kéo thì dấu nhấp nháy mất sau mọi lần đổi kích thước; giữ lại cho biết bạn bắt đầu từ đâu, và "Lưu thành…" điền sẵn tên đó.
- **`Ctrl+Shift+Y` khi console đang bị một khung phóng to che thì hiện console** thay vì đóng nó. Lý do: bạn không thấy nó, nên "bật/tắt" nghĩa là "hiện".
- **Hỏi ghi đè / xóa bố cục ngay trong hộp thoại**, không mở thêm hộp xác nhận chung. Lý do: tránh hai bẫy focus chồng nhau.
- **`layouts.json` đọc không được thì bố cục chỉ đọc trong phiên đó; hỏng thì sao lưu rồi dùng Cổ điển.** Lần chạy đầu (chưa có gì) dùng Cổ điển, không thông báo.

### Review và sửa

- 7 task cài đặt, mỗi task có một agent viết và một agent khác review (đúng thiết kế + chất lượng), sửa rồi review lại, tối đa 5 vòng. Số vòng sửa: task 4 (explorer giao diện) 2 vòng, các task còn lại 1 vòng mỗi task, tổng 8 vòng; task nào cũng kết thúc với review sạch.
- Hai lần review "chưa đúng thiết kế" ở task 6 và 7 (vị trí Lịch sử trong Cổ điển, và bật/tắt khung khi đang phóng to) đã được xử lý như mô tả ở trên.
- Một **review toàn nhánh** (`ec9fc7b..7a88a37`): kết luận "sẵn sàng sau khi sửa", 10 điểm (2 quan trọng: lệnh mạng chạy ngầm làm tràn console, và bấm dòng console không thấy kết quả khi khung đang phóng to; 8 điểm nhỏ). **Một đợt sửa** (3 commit `6b2d142..6d0b53e`), review lại: 10/10 đã xử lý, không phát sinh lỗi mới.

### Kiểm thử (HEAD `6d0b53e`)

- `go build`, `go vet`, `go test ./...`: tất cả package ok (git và svn chạy với binary thật). `GOOS=darwin GOARCH=arm64 go vet ./...`: sạch.
- `svelte-check`: 0 lỗi, 0 cảnh báo. vitest: 56 tệp, **566 test** qua.
- Playwright (trừ perf): **245 test** qua, kể cả các ảnh so sánh giao diện.
- Hiệu năng explorer: mở + lọc **10 000 tệp ≈ 0.75 s** (756 ms), ngân sách 1.5 s.
- `SourceHub.exe`: **16 592 896 byte (15.8 MiB)**, dưới giới hạn 20 MB.

### Chưa kiểm chứng / còn để lại

- **`go test -race` chưa chạy**, vì máy này không có gcc. Có một chỗ nghi ngờ chạy đua (bộ đọc output sau khi tiến trình thoát). Nên chạy `-race` trên CI macOS.
- **Giới hạn 200 000 mục của explorer chưa đo** trên repo thật lớn. Snapshot gom toàn bộ danh sách trước khi cắt, nên repo có cả triệu tệp chưa theo dõi sẽ tốn bộ nhớ.
- **Tùy chọn explorer không bao giờ được dọn**: dự án đã xóa vẫn để lại tùy chọn trong settings.
- **Không giới hạn số bố cục đã lưu.**
- **Bố cục Cổ điển lần đầu không lấy lại kích thước các thanh chia cũ** đã lưu trước khi có dock.
- **`wt.exe -d` hiểu sai thư mục có dấu `;`** trong tên (Windows Terminal coi `;` là phân cách lệnh). Dấu phẩy thì không sao.
- **Chưa chạy trên máy Mac thật, và chưa có người dùng thử trong app thật** (bản exe trong WebView2). e2e chạy giao diện trên Chromium với dữ liệu giả; test Go chạy git/svn thật. Danh sách kiểm tra tay nằm trong [verification.md](verification.md).
- Các điểm nhỏ khác để lại:
  - Sửa dự án trong vòng 300 ms trước khi đóng app có thể bị mất.
  - Trên ổ mạng chết, lệnh kiểm tra thư mục có thể treo: các goroutine `os.Stat` của danh sách dự án bị bỏ lại, và "Mở trong Explorer" của khung Dự án có thể đứng chờ (chỉ khi bạn bấm).
  - Dự án bị đóng/xóa không hỏi khi đang có thao tác chạy (giống `Ctrl+W` hiện nay).
  - `Esc` trên một ô tích bên trong khung không khôi phục khung đang phóng to.
  - Bật/tắt chi tiết commit làm danh sách Lịch sử mất vị trí cuộn.
  - Duyệt thư mục chưa theo dõi của SVN không hủy giữa chừng được và không xét `svn:ignore` bên trong.
  - Test tốc độ xả console có ngưỡng 400 ms, có thể chập chờn trên máy CI chậm.

## Thanh trạng thái và khóa layout (yêu cầu thêm, 17/12/2026)

### Đã làm gì
- **Thanh trạng thái** (cao 24px, đáy cửa sổ) thay cho dòng "Updating…" từng đẩy dock xuống mỗi khi chạy thao tác:
  - Trái: khi đang chạy thì có spinner, tên thao tác, bước hiện tại, thanh tiến độ, % và nút ✕ để hủy. Xong thì giữ kết quả cuối, ví dụ "✓ Update xong · 2 phút trước" (hoặc lỗi / đã hủy, rê chuột để xem lỗi). Bấm vào sẽ mở Console để xem từng file.
  - Phải: nhánh / revision (`main ↑2 ↓1`, SVN: `trunk r1287 ↓2`). Với Git, bấm vào mở bảng chuyển nhánh (Ctrl+P); với SVN thì mở hộp thoại Switch. Chip nhánh trên toolbar đã được bỏ.
- **Khóa layout**: bật bằng nút 🔒 ở góc phải thanh trạng thái, hoặc View ▸ Layout ▸ Khóa layout. Khi khóa:
  - vẫn kéo đường chia để đổi kích thước được;
  - không kéo tab sang chỗ khác được;
  - tab không còn nút ✕, phím Delete trên tab cũng không làm gì;
  - mục "Move panel to…" trong bảng lệnh bị tắt.
  - Trạng thái khóa được nhớ qua các lần mở app.
- Toast được đẩy lên trên thanh trạng thái để không che nó.

### Quyết định
- **Khi khóa vẫn cho chọn preset / layout đã lưu và bật tắt qua View ▸ Panels.** Lý do: khóa để chống kéo nhầm hay đóng nhầm bằng chuột; các thao tác qua menu là chủ ý của người dùng. Nếu sai thì chỉ cần thêm điều kiện `!dockLock.on` vào các lệnh đó.
- **Phóng to nhóm (double-click tab, Esc để thu về) vẫn chạy khi khóa.** Lý do: đó là cách xem tạm, không đổi bố cục đã lưu.
- **Trạng thái khóa lưu trong localStorage của máy, không lưu vào layouts.json.** Lý do: không phải sửa backend; mức zoom cũng đang được lưu theo cách này. Cái giá: khóa không đi theo layout đã lưu.
- **Kết quả thao tác cuối chỉ giữ trong phiên và mất khi đóng tab repo.** Đăng nhập SVN bị hủy cũng được ghi là lỗi.

### Kiểm thử
- Unit test: lệnh khóa (trạng thái checked, localStorage, tắt "Move panel to…") và menu View ▸ Layout.
- E2E: `statusbar.spec.ts` (tiến độ nằm dưới dock, kết quả cuối, chip nhánh với Git và SVN) và `dock.spec.ts` (khi khóa thì không kéo được, không có ✕, Delete không làm gì, vẫn resize được, khóa còn sau reload, mở khóa thì kéo lại được).
- `refs.spec.ts` trước đây tìm nhánh mới qua chip nhánh trên toolbar; nay tìm trong cây nhánh ở sidebar.

## Luồng làm việc kiểu SmartGit / SmartSVN (kế hoạch 2026-12-17-smartgit-flow, 17/12/2026)

Kế hoạch: `docs/superpowers/plans/2026-12-17-smartgit-flow.md`. Spec: `docs/superpowers/specs/2026-12-17-smartgit-flow-design.md`. Nhánh `feat/smartgit-flow`.

### Đã làm gì
1. **Dock ổn định**: ở Classic, Diff và History nằm cạnh nhau (Diff 60 %, History 40 % cột phải). Chọn view chỉ đưa panel ra nếu nó đang ẩn sau tab khác, không bao giờ ẩn panel nào. `LAYOUT_VERSION` = 2; layout Classic đã lưu ở bản 1 được thay bằng Classic mới.
2. **Pull bị chặn vì có thay đổi cục bộ**: hỏi "Stash và pull", stash, pull, rồi trả lại. Nếu trả lại bị xung đột hoặc pull hỏng giữa chừng thì thay đổi vẫn nằm trong stash và app nói rõ. Nhận cả thông báo của `pull --rebase`.
3. **Lần pull đầu hỏi Merge hay Rebase** (nhớ luôn). **Đồng bộ** (Synchronize) = pull rồi push, ở menu Push và Repository.
4. **History**: dòng "Uncommitted changes (n)" ở trên cùng; commit chưa push có vạch màu, lấy từ `git rev-list @{upstream}..HEAD`.
5. **Xung đột**: thanh trên diff của file xung đột có Mở merge editor, Lấy bản ours, Lấy bản theirs, Đánh dấu đã giải quyết.
6. **Explorer Files**: khi bộ lọc trạng thái che file đã thay đổi thì có dòng nhắc kèm nút Hiện, và bảng ngả đỏ nhạt.
7. **Toolbar**: thêm nút Merge…, nút Theme chuyển lên thanh tiêu đề.
8. **Thay đổi mới trên remote**: mỗi 5 phút (và khi focus cửa sổ, tối đa 1 lần/phút) chạy `ls-remote` ngầm, tối đa 2 repo cùng lúc. Tab có chấm xanh, nút Pull có nhãn "mới". Không bao giờ bật cửa sổ đăng nhập (`execx.NoPrompt`).

### Quyết định
- **"Nhớ lựa chọn" khi hỏi Merge/Rebase là ngầm định**, vì hộp thoại không có ô đánh dấu. Lý do: spec chỉ nói "được nhớ". Nếu sai thì thêm ô đánh dấu.
- **Trên tab SVN, mục Synchronize trong menu Repository bị mờ chứ không ẩn.** Lý do: Stash và Interactive rebase cũng đang mờ như vậy. Nếu sai thì ẩn cả nhóm lệnh chỉ dành cho Git.
- **Vạch "chưa push" lấy danh sách thật từ backend, không lấy "n commit đầu" như kế hoạch.** Lý do: History hiển thị mọi nhánh theo topo-order nên n dòng đầu không phải là các commit chưa push. Cái giá: thêm một lệnh `rev-list` mỗi lần làm mới trạng thái khi `ahead > 0`.
- **Với Git, "Đánh dấu đã giải quyết" là stage file.** Lý do: spec liệt kê nút này mà không phân biệt Git hay SVN.
- **Synchronize luôn pull trước khi có upstream.** Lý do: số `behind` chỉ đúng theo lần fetch trước. SmartGit cũng làm vậy. Cái giá: thêm một lượt mạng, và có thể hỏi Merge/Rebase lần đầu.
- **Ở Classic, Diff lấy 60 %, History 40 %.** Lý do: Diff là panel dùng hằng ngày. Cái giá: History chật trên màn hình thấp (khoảng 1 dòng commit ở 1280×800).
- **Chưa làm** theo spec mục 4: commit incoming màu xanh, nút Working Tree xanh khi sạch. Kế hoạch không có hai việc này; để làm sau.

### Kiểm thử
- Go: `TestPullDirtyTreeCode`, `TestPullRebaseDirtyTreeCode`, `TestUnpushedHashes`, `TestRemoteHeads*` (git thật với remote bare).
- Vitest 591/591; `svelte-check` 0 lỗi; e2e mới hoặc sửa: `sync.spec.ts`, `refs.spec.ts`, `dock.spec.ts`, `layouts.spec.ts`, `flows.spec.ts`, `merge-editor.spec.ts`, `explorer.spec.ts`, `a11y.spec.ts`.
- Các lỗi e2e có sẵn từ trước không đổi (baseline smartsvn/focusdiff, perf).

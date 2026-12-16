# Thiết kế: Không gian làm việc — bố cục kéo thả, quản lý dự án, explorer, console

Ngày: 2026-12-16
Bổ sung cho: [2026-12-15-source-control-client-design.md](2026-12-15-source-control-client-design.md)

## 1. Mục đích và lý do

Sau khi hoàn thiện lộ trình Git + SVN, người dùng muốn SourceHub là một **không gian làm việc** giống SmartSVN/SmartGit, chứ không chỉ là công cụ commit/pull. Có 4 việc, độc lập với nhau:

1. **Quản lý dự án:** chuyển qua lại giữa các project cho dễ. Khi mở khoảng 10 project, hàng tab trên cùng trông rất loạn. Người dùng muốn một danh sách có thư mục nhóm, và **chọn được trong Cài đặt** giữa kiểu tab và kiểu danh sách.
2. **Project explorer:** cây thư mục và bảng tệp kiểu SmartSVN (ảnh mẫu người dùng gửi). Bảng có trạng thái local và remote, revision cuối, thư mục tương đối, cùng các nút ẩn/hiện từng loại tệp.
3. **Console:** một khung ở dưới, **chữ chạy liên tục** khi lệnh đang chạy. Nhờ đó người dùng biết mình vừa làm gì, và khi update/pull thì thấy tệp nào đang về.
4. **Bố cục kéo thả tự do:** các khung kéo thả được, có 2–3 bố cục mẫu, tạo được bố cục mới và lưu lại.

Thứ tự làm: Console → Explorer → Quản lý dự án → Bố cục. Bố cục làm sau cùng vì nó phải sắp xếp cả các khung mới (Explorer, Console).

## 2. Mục tiêu, không làm, phản mục tiêu

**Mục tiêu**
- Cả 4 tính năng dùng được cho cả Git lẫn SVN, có giao diện tiếng Việt và tiếng Anh, chạy được trên Windows và macOS.
- Explorer vẫn mượt với repo khoảng 10.000 tệp; mốc so sánh là repo 7468 tệp trong ảnh mẫu.
- Mọi lựa chọn của người dùng đều được lưu, mở lại app vẫn còn: kiểu tab hay danh sách, thư mục nhóm dự án, bộ lọc explorer theo từng dự án, bố cục đang dùng và các bố cục đã lưu.

**Không làm**
- Không làm trình soạn thảo code. Bấm đúp một tệp thì mở diff, hoặc mở tệp bằng chương trình mặc định của hệ điều hành.
- Không có terminal gõ lệnh trong console: console chỉ để xem.
- Không kéo khung ra thành cửa sổ riêng (floating/popout window).

**Phản mục tiêu** (làm đúng chức năng nhưng vẫn tính là hỏng)
- Console làm lộ mật khẩu, token hoặc URL có chứa thông tin đăng nhập.
- Explorer làm app giật khi mở repo lớn, hoặc tự gọi server SVN liên tục.
- Bố cục kéo thả làm mất các phím tắt, thao tác bàn phím hoặc trợ năng đang có.
- Bố cục bị hỏng sau khi cập nhật app, khiến người dùng mắc kẹt: phải luôn có đường "Khôi phục bố cục mặc định".
- Chế độ danh sách làm chậm việc chuyển dự án so với chuyển tab hiện nay.

## 3. Ràng buộc

- Giữ nguyên stack: Go 1.26 + Wails v2.17, Svelte 5 + TypeScript + Tailwind v4. Thêm đúng một thư viện ngoài là **dockview-core** (MIT).
- Bản exe phải nhỏ hơn 20 MB (hiện là 15.1 MB).
- Theo các quy tắc an toàn hiện có:
  - đường dẫn đưa cho lệnh svn phải ở dạng `./rel@`, URL phải có `@peg`;
  - mọi thao tác ghi đi qua hàng đợi ghi của repo;
  - mọi lỗi đi qua mã `apperr` kèm câu thông báo tiếng Việt và tiếng Anh;
  - có test Go với git/svn thật, vitest, và Playwright trên dev-mock.
- Phím tắt khai báo trong `commands.ts`; trên macOS phím `Ctrl` tự đổi thành `⌘`, giữ nguyên các ngoại lệ đang có.
- Khi đang mở dialog (danh sách `openDialogs`), phím tắt toàn cục phải bị chặn như hiện nay.

## 4. Cách làm đã cân nhắc

**Hệ thống kéo thả khung.**
1. **dockview-core (đã chọn).** Thư viện chuyên cho bố cục kiểu IDE: kéo khung thả vào cạnh trái/phải/trên/dưới hoặc vào giữa để gộp thành tab, chỉnh kích thước, và `toJSON()`/`fromJSON()` để lưu và khôi phục. Bản vanilla không phụ thuộc framework nào. Ta gắn component Svelte vào từng khung bằng `mount()`/`unmount()`. Cái giá: thêm một thư viện, cần đo dung lượng thực tế khi build.
2. Tự viết hệ thống docking: nắm toàn quyền nhưng tốn công gấp nhiều lần và dễ phát sinh lỗi khi kéo thả.
3. Lưới cố định có vài ô để chọn: không phải kéo thả tự do như người dùng yêu cầu, nên loại.

Người dùng đã chọn cách 1.

**Các phần còn lại** đi theo cách app đang làm: thêm interface tùy chọn và cờ capability ở `internal/vcs`, binding mới ở `internal/app`, state store bằng Svelte 5.

## 5. Thiết kế từng phần

### 5.1 Console (làm đầu tiên)

**Nguồn dữ liệu.**
- `execx.Runner` thêm một hook tùy chọn để báo các sự kiện của tiến trình: bắt đầu, từng dòng stdout/stderr, kết thúc (mã thoát, thời gian chạy).
- App gắn vào hook đó và phát sự kiện Wails `console:line`, kèm repo id, op id, loại dòng, nội dung và thời điểm.
- Giữ một bộ đệm vòng gồm 5000 dòng gần nhất ở backend, để mở lại khung console không bị mất những gì đã xảy ra trong phiên.

**Lọc.**
- Mỗi lệnh được gắn nhãn **ghi** (update, pull, push, commit, merge, switch, revert, add, rm, lock…) hoặc **đọc ngầm** (status, log, diff, info, ls-files… mà app tự chạy khi làm mới).
- Mặc định chỉ hiện lệnh ghi, cùng các lệnh mạng do người dùng bấm (fetch). Có nút "Hiện cả lệnh nền" để thấy toàn bộ.

**An toàn.**
- Mọi dòng, kể cả dòng lệnh, phải đi qua bộ che trước khi phát ra: che mật khẩu, token, URL có `user:pass@`, và giá trị của `--password`.
- Mở rộng các hàm `redactText`/`redactURL` hiện có thành một gói dùng chung.
- Tham số truyền qua stdin (mật khẩu SVN) không bao giờ được in ra.

**Giao diện.**
- Khung Console có thanh công cụ: ô tìm, nút Xóa, nút tự cuộn theo dòng mới, nút hiện lệnh nền, và bộ lọc theo dự án (dự án hiện tại hoặc tất cả).
- Mỗi lệnh là một khối: giờ, tên dự án, dòng lệnh rút gọn (tên chương trình + đối số, không có đường dẫn tuyệt đối dài), rồi các dòng kết quả, cuối khối là ✓/✗ kèm thời gian chạy.
- Các dòng tệp của `svn update/switch/merge` (`U/A/D/C/G path`) và của `git pull/merge` (danh sách tệp thay đổi) được tô màu theo loại. Bấm vào thì chọn tệp đó trong Explorer, nếu khung Explorer đang mở.
- Danh sách dòng dùng ảo hóa (virtual list) để không giật khi có hàng nghìn dòng.
- Phím tắt `Ctrl+Shift+Y` để mở/đóng. Ở bố cục kéo thả thì đây là khung "Console".
- Phím `Ctrl+\`` hiện đã dùng cho "Mở terminal", nên **không dùng lại**.

### 5.2 Project explorer

**Backend.** Thêm interface tùy chọn `vcs.Explorer` cùng cờ `Capabilities.Explorer`:
- `Tree(ctx) (ExplorerSnapshot, error)` trả về danh sách phẳng mọi mục, mỗi mục gồm `Path` (tương đối, dùng `/`), `Dir bool`, `Local` (unchanged | modified | added | deleted | missing | renamed | untracked | ignored | conflicted | locked…), `LastRev`, `LastAuthor`, `Size`, `LockOwner`.
  - **SVN:** `svn status -v --xml` cho tất cả mục, đã có sẵn revision cuối và tác giả. Thêm `--no-ignore` để thấy tệp bị bỏ qua.
  - **Git:** `ls-files -z` (tệp được theo dõi) + `status --porcelain=v2 -z --ignored=matching` + `ls-files -o --exclude-standard`. `LastRev` để trống ở bước này.
- `RemoteStatus(ctx) (map[path]RemoteState, error)` báo tệp nào sẽ thay đổi khi update:
  - **SVN:** `svn status -u --xml`. Lệnh này gọi server, nên chỉ chạy khi người dùng bấm Làm mới remote, hoặc ngay sau Fetch/Update.
  - **Git:** `git diff --name-status HEAD...@{upstream}` dựa trên kết quả fetch gần nhất, không gọi mạng.
- `LastCommits(ctx, paths []string) (map[path]Commit, error)` (chỉ Git): frontend gọi theo lô cho **các dòng đang hiện** trên màn hình, có cache theo HEAD.
- Snapshot được tính lại khi bộ theo dõi tệp báo có thay đổi. Phần Local làm mới nhẹ theo kết quả `status` đang có, không phải đọc lại toàn bộ cây mỗi lần.

**Giao diện.** Hai khung, có thể đặt riêng trong bố cục:
- **Thư mục:** cây thư mục. Mỗi thư mục có số tệp `(n)` và một chấm nếu bên trong có tệp thay đổi. Điều hướng bằng bàn phím kiểu tree (dùng lại phần có sẵn của trình duyệt repo SVN). Bấm chuột phải: mở trong Explorer/Finder, cập nhật thư mục (SVN), ignore.
- **Tệp:** bảng ảo hóa, hiện các tệp của thư mục đang chọn **kể cả thư mục con**. Các cột:
  - Name: biểu tượng theo loại tệp + tên;
  - Local State;
  - Remote State;
  - Last Rev;
  - Relative Directory;
  - thêm Tác giả và Khóa nếu là SVN.

  Bảng có các chức năng:
  - **Sắp xếp** theo từng cột, đổi được độ rộng cột.
  - **Ô lọc tên.**
  - **Nút bật/tắt theo trạng thái**, kèm số đếm: Không đổi, Đã sửa, Mới, Chưa theo dõi, Bị bỏ qua, Thiếu/Xóa, Xung đột, Đổi trên server. Mặc định hiện tất cả trừ Bị bỏ qua.
  - **Menu "Loại tệp"** để lọc theo nhóm (Code, Web, Dữ liệu/Cấu hình, Tài liệu, Ảnh, Nhị phân/Lưu trữ, Khác) hoặc theo đuôi tệp cụ thể có trong repo.
  - Bộ lọc **lưu riêng cho từng dự án** (trong settings, theo repo id).
- **Thao tác trên tệp.** Bấm đúp mở diff, hoặc xem tệp nếu tệp không đổi. Bấm chuột phải có các lệnh dùng lại từ app (đều đã có sẵn): xem diff, lịch sử, blame, mở bằng chương trình mặc định, hiện trong Explorer/Finder, thêm, xóa, đổi tên, ignore, khôi phục (discard), lock/unlock, thuộc tính. Chọn nhiều tệp được.
- **Biểu tượng loại tệp** dùng một bảng ánh xạ đuôi tệp → nhóm → biểu tượng `lucide` + màu nhóm. Không thêm bộ icon riêng để app nhẹ.

### 5.3 Quản lý dự án

**Lưu trữ.** Settings thêm các trường:
- `projectNav`: `"tabs"` hoặc `"list"`, mặc định là `"tabs"` để người đang quen không bị đổi giao diện bất ngờ.
- `projects`: danh sách dự án (đường dẫn, tên hiển thị, loại, nhóm).
- `groups`: danh sách thư mục nhóm (id, tên, thứ tự, đang thu gọn hay mở).

Lần đầu bật kiểu danh sách, app lấy danh sách Recent và các tab đang mở để điền sẵn, cho vào nhóm "Chưa phân loại".

**Giao diện kiểu danh sách.**
- Khung "Dự án" có ô tìm, cây nhóm → dự án, và nút "+ Thêm dự án" (mở thư mục, clone hoặc checkout).
- Mỗi dòng có: tên, nhãn GIT/SVN, nhánh hiện tại, một chấm nếu có thay đổi chưa commit, và dấu "đang mở" nếu dự án đang chạy ngầm.
- Bấm vào dòng để chuyển dự án. Kéo thả để đổi thứ tự hoặc chuyển dự án sang nhóm khác. Bấm chuột phải: đổi tên hiển thị, chuyển nhóm, xóa khỏi danh sách (không xóa trên đĩa), mở trong Explorer, đóng (ngừng chạy ngầm).
- Có thể tạo, đổi tên, xóa nhóm. Xóa nhóm thì các dự án bên trong chuyển về "Chưa phân loại".
- Bàn phím: tree có roving focus. Có thêm lệnh mới **"Chuyển dự án…"** với phím tắt `Ctrl+Shift+O`, mở danh sách dự án trong bảng lệnh. Không dùng `Ctrl+P` vì phím này đang là "nhảy tới nhánh".

**Hành vi khi chạy.**
- Ở kiểu danh sách, **thanh tab bị ẩn**. Các dự án đã mở vẫn giữ trạng thái như tab hiện nay: `ui.tabs` vẫn là nguồn sự thật cho các dự án đang mở, danh sách chỉ là cách hiển thị khác.
- Chuyển qua lại phải tức thì như chuyển tab.
- Có giới hạn số dự án chạy ngầm, mặc định là 10. Vượt quá thì dự án ít dùng nhất được đóng lại (theo thứ tự MRU), trừ dự án đang có thao tác chạy.
- Các phím tắt `Ctrl+Tab` và `Ctrl+W` giữ nguyên ý nghĩa: `Ctrl+Tab` chuyển giữa các dự án đang mở theo thứ tự MRU, `Ctrl+W` đóng dự án hiện tại (ngừng chạy ngầm, vẫn còn trong danh sách).
- Trong Cài đặt có lựa chọn "Điều hướng dự án: Tab | Danh sách". Đổi qua lại không mất dữ liệu. Lệnh này cũng có trong menu Xem.

### 5.4 Bố cục kéo thả (làm cuối cùng)

**Khung.** Mỗi phần giao diện hiện có hoặc mới trở thành một khung (panel) có id ổn định:

| id | Khung |
|---|---|
| `projects` | Dự án (chỉ có ở kiểu danh sách) |
| `sidebar` | Điều hướng repo: thay đổi/lịch sử, nhánh, remote, tag, stash… |
| `changes` | Danh sách thay đổi + ô commit |
| `diff` | Diff / trình gộp xung đột |
| `history` | Lịch sử commit |
| `commit-detail` | Chi tiết commit |
| `dirs` | Explorer: Thư mục |
| `files` | Explorer: Tệp |
| `console` | Console |

Thanh tiêu đề, menu và thanh công cụ **không** nằm trong hệ thống dock.

**dockview-core.**
- Một `DockviewComponent` được tạo trong `RepoView`. Mỗi khung là một renderer gắn component Svelte bằng `mount()` và gỡ bằng `unmount()`.
- Vùng chứa chung giữ một lần các tab dự án đang mở, như hiện nay. Mỗi khung nhận dự án đang hoạt động qua state, không tạo một dockview riêng cho mỗi dự án.
- Bố cục là **của toàn app, không theo từng dự án**, để chuyển dự án không làm nhảy bố cục.
- Một số khung có kiểu riêng theo Git/SVN, ví dụ khung Thay đổi của SVN hiện lựa chọn ảo thay vì staging, giống như hiện nay.

**Thao tác người dùng.**
- Kéo tab khung thả vào cạnh của khung khác để chia đôi, hoặc vào giữa để gộp thành tab.
- Kéo đường chia để đổi kích thước.
- **Ẩn/hiện khung từ menu** (người dùng yêu cầu):
  - Menu **Xem → Khung** liệt kê đủ 9 khung, mỗi mục có dấu tích ☑/☐. Bấm vào để ẩn hoặc hiện khung đó. Bảng lệnh cũng có các lệnh "Ẩn/hiện khung …" tương ứng.
  - Khung bị ẩn **nhớ vị trí cũ** (nhóm, cạnh, kích thước): hiện lại thì về đúng chỗ đó. Nếu chỗ cũ không còn thì khung được gắn vào cạnh phải.
  - Nút ✕ trên tab của khung có tác dụng giống bỏ dấu tích.
  - Dưới cùng menu có thêm "Hiện tất cả khung" và "Khôi phục bố cục mặc định".
  - Trạng thái ẩn/hiện là một phần của bố cục, nên được lưu cùng bố cục hiện tại và cùng mỗi bố cục đã lưu.

**Mẫu và lưu bố cục.**
- 3 bố cục mẫu viết sẵn bằng JSON:
  - **Cổ điển:** giống hệt bố cục hiện nay.
  - **Kiểu SmartSVN:** cây thư mục bên trái, bảng tệp bên phải, diff ở dưới bảng tệp, console dưới cùng.
  - **Tập trung diff:** danh sách thay đổi hẹp, diff chiếm phần lớn màn hình, console thu nhỏ.
- Menu Xem → Bố cục có: chọn mẫu, các bố cục đã lưu, "Lưu bố cục hiện tại thành…" (đặt tên, ghi đè nếu trùng tên có hỏi lại), "Quản lý bố cục…" (đổi tên, xóa), "Khôi phục mặc định".
- Bố cục đang dùng tự lưu sau mỗi thay đổi, có debounce.
- Settings lưu `layout.current` (JSON) và `layout.saved` (tên → JSON), kèm `layoutVersion`.
- Khi nạp một JSON không hợp lệ, hoặc tham chiếu khung không còn tồn tại, thì dùng bố cục "Cổ điển" và báo một thông báo nhẹ. Không bao giờ để màn hình trắng.

**Bàn phím và trợ năng.**
- Mỗi khung là một landmark có nhãn.
- Phím `F6` / `Shift+F6` chuyển focus vòng qua các khung.
- Tab của khung truy cập được bằng bàn phím. dockview có hỗ trợ bàn phím cơ bản, phần nào thiếu thì bổ sung.
- Kéo thả bằng chuột là chính. Người không dùng chuột có thể dùng lệnh "Di chuyển khung tới…" trong bảng lệnh (trái/phải/trên/dưới/gộp tab với…).

**Giao diện.** Theme của dockview được viết lại bằng token CSS của app (`app.css`), đồng bộ với theme tối/sáng hiện có. Không dùng theme mặc định của dockview.

## 6. Kiểm thử

- **Go:**
  - Explorer với git/svn thật: trạng thái từng loại, tệp bị bỏ qua, xung đột, khóa, `svn status -u` trên repo `file://`, tên tệp tiếng Việt và tên có `@`.
  - Hook console: dòng được phát ra đúng thứ tự và được che thông tin nhạy cảm (test có URL kèm mật khẩu).
  - Settings: các trường mới vẫn đọc được từ file settings cũ.
- **vitest:**
  - bảng loại tệp;
  - bộ lọc explorer;
  - phân loại lệnh ghi/đọc;
  - kiểm tra và di chuyển JSON bố cục, kể cả JSON hỏng;
  - logic nhóm dự án.
- **Playwright** (dev-mock):
  - console chạy liên tục khi update;
  - explorer lọc và sắp xếp được với 10k tệp giả lập (có đo hiệu năng);
  - chuyển qua lại tab/danh sách, kéo dự án vào nhóm;
  - kéo một khung sang cạnh khác rồi tải lại trang thấy bố cục vẫn còn;
  - chọn bố cục mẫu, lưu bố cục mới;
  - phím tắt bị chặn khi dialog mở;
  - ảnh mẫu giao diện cho 3 bố cục ở theme tối và sáng.
- **Gate hiện có:** `go vet` cho darwin, svelte-check 0 lỗi, dung lượng exe dưới 20 MB.

## 7. Phần để người làm tự quyết

- Định dạng chi tiết của sự kiện console và kích thước lô `LastCommits`.
- Bảng ánh xạ đuôi tệp → nhóm (miễn là phủ được các đuôi phổ biến của Java, C/C++, C#, JS/TS, Python, Go, web, cấu hình, tài liệu, ảnh).
- Toạ độ và tỉ lệ cụ thể của 3 bố cục mẫu.
- Cách tách các view hiện có (LocalChanges, History…) thành khung độc lập, miễn là hành vi và các test đang có không đổi.

## 8. Quyết định bổ sung sau review

Các điểm dưới đây do người viết thiết kế tự quyết (không phải người dùng chọn). Mỗi điểm kèm lý do.

1. **Khung không áp dụng cho repo đang mở** (ví dụ phần staging của Git khi đang mở SVN, hoặc một khung cần capability mà repo không có) vẫn được gắn vào bố cục và hiện một **trạng thái trống có giải thích**, chứ không bị ẩn. Lý do: bố cục là của cả app; nếu ẩn khung theo loại repo thì chuyển dự án sẽ làm bố cục nhảy lung tung. Nhờ vậy, khi kiểm tra một bố cục, chỉ cần xem các id khung có nằm trong danh sách ở 5.4 không; không phụ thuộc vào capability.
2. **Phạm vi của dock:** chỉ các khung trong bảng 5.4 được kéo thả. Các màn hình đang có vẫn hiện **bên trong khung tương ứng** như một chế độ, đúng như hiện nay:
   - trình gộp xung đột thay chỗ diff trong khung `diff`;
   - trình duyệt repo, đồ thị revision, lịch sử tệp và blame hiện trong khung `history`.

   Lý do: giữ nguyên hành vi và các test Playwright đang có, đồng thời giảm khối lượng tái cấu trúc.
3. **Khung "Dự án" đóng được.** Khi đã đóng, người dùng vẫn chuyển dự án được bằng lệnh "Chuyển dự án…" (`Ctrl+Shift+O`) hoặc mở lại khung từ menu Xem → Khung. Khi không có dự án nào đang mở, vùng làm việc hiện màn hình chào (Welcome), còn khung Dự án vẫn hiện danh sách để chọn. `Ctrl+W` khi không có dự án nào đang mở thì không làm gì.
4. **Lưu trữ:**
   - Danh sách dự án và nhóm (`projects`, `groups`) nằm trong `settings.json`, chạy **song song** với Recent: Recent vẫn là lịch sử "mở gần đây", còn `projects` là danh sách người dùng tự sắp xếp.
   - Mở một thư mục mới sẽ tự thêm nó vào "Chưa phân loại".
   - Dự án có đường dẫn không còn tồn tại thì hiện mờ, bấm chuột phải có hai lựa chọn: "Chọn lại thư mục…" và "Xóa khỏi danh sách".
   - Bố cục lưu ở **file riêng** `layouts.json`, cùng thư mục với settings, ghi bằng cách atomic (ghi ra file tạm rồi đổi tên) và có debounce. Lý do: bố cục thay đổi liên tục khi kéo thả, không nên ghi đè cả file settings mỗi lần.
   - Tất cả đi qua hàng đợi lưu đang có của package settings, nên không có hai lần ghi cùng lúc.
5. **Explorer chỉ tính khi cần:** snapshot của một dự án chỉ được tính và cập nhật khi khung Thư mục hoặc Tệp **đang hiện** và dự án đó **đang hoạt động**. Khi rời khỏi dự án, snapshot được giữ lại tối đa cho 3 dự án gần nhất (LRU) để quay lại nhanh, còn lại thì giải phóng. Lý do: không tốn CPU và bộ nhớ cho tối đa 10 dự án chạy ngầm.
6. **Phân loại lệnh trong console:**
   - Dùng danh sách lệnh con của git/svn để phân biệt ghi / mạng / đọc. Ngoài ra, lệnh nào chạy qua `startOp` (thao tác người dùng bấm: fetch, pull, push, update, clone…) thì gắn cờ "người dùng". Không phải sửa từng chỗ gọi lệnh trong `internal/vcs`.
   - Bộ đệm vòng **dùng chung cho cả app** (5000 dòng), mỗi dòng mang repo id. Bộ lọc "dự án hiện tại" hoạt động ở frontend.
7. **Dung lượng dockview-core:** đo khi build. Nếu exe vượt 20 MB (rất khó xảy ra vì đây là JS đã nén) hoặc không build được trên macOS, thì dừng phần bố cục và báo lại người dùng trước khi đổi sang cách khác, không tự ý chuyển cách.

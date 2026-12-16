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

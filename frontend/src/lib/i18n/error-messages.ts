// Backend error codes → text. The Go side returns known errors as JSON
// {"code","params","detail"} (internal/apperr); translateError() looks up
// "err.<code>" here and fills {param} placeholders from params.
// A Go test (internal/apperr/codes_test.go) checks that every code used in
// internal/ has an entry here.
export const errorMessages: { vi: Record<string, string>; en: Record<string, string> } = {
  vi: {
    // app
    'err.repo_not_open': 'Repo chưa được mở',
    'err.app_not_ready': 'Ứng dụng chưa sẵn sàng',
    'err.invalid_theme': 'Giao diện không hợp lệ (system | dark | light)',
    'err.invalid_language': 'Ngôn ngữ không hợp lệ',
    'err.invalid_repo_kind': 'Loại repo không hợp lệ: {kind}',
    'err.ambiguous_repo': 'Thư mục {root} có cả Git và SVN',
    'err.unsupported': 'Loại repo này không hỗ trợ thao tác này',
    'err.busy': 'Đang có một thao tác khác chạy — hãy đợi nó xong',
    'err.internal': 'Lỗi nội bộ',
    'err.not_repo': 'Thư mục không phải repo Git hoặc SVN',
    'err.open_failed': 'Không mở được thư mục {path}',
    'err.pick_folder_failed': 'Không mở được hộp thoại chọn thư mục',
    'err.settings_save_failed': 'Không lưu được cài đặt',
    'err.open_explorer_failed': 'Không mở được trình quản lý tệp',
    'err.open_terminal_failed': 'Không mở được terminal',
    'err.watch_failed': 'Tự làm mới đã tắt — hãy dùng Làm mới',
    'err.watch_degraded': 'Tự làm mới bị hạn chế: không theo dõi được thư mục git liên kết (worktree/submodule) — thay đổi nhánh/commit có thể không tự hiện, hãy dùng Làm mới',
    'err.stale_repo': 'Repo đã được đóng hoặc mở lại — thao tác này thuộc phiên trước nên đã bị bỏ qua',
    'err.changed_since_confirm': 'Tệp đã thay đổi kể từ lúc bạn xác nhận — hãy xem lại',
    'err.fingerprint_failed': 'Không đọc được tệp để kiểm tra: {path}',
    'err.content_changed': "'{path}' đã thay đổi kể từ lúc bạn chọn dòng — hãy xem lại",
    'err.line_staging_unsupported': "Không thể chọn từng dòng của '{path}' (tệp xung đột, liên kết hoặc không phải UTF-8) — hãy thao tác cả tệp",

    // process execution
    'err.repo_closed': 'Repo đã đóng',
    'err.canceled': 'Đã hủy',
    'err.timeout': 'Quá thời gian chờ',
    'err.command_failed': 'Lệnh thất bại (mã {exitCode}): {command}',

    // git binary
    'err.git_not_found': 'Không tìm thấy git. Hãy cài Git ≥ 2.30 từ https://git-scm.com/download/win',
    'err.git_too_old': 'Phiên bản git quá cũ ({version}); cần ≥ 2.30. Hãy cập nhật từ https://git-scm.com/download/win',
    'err.git_version_unreadable': 'Không đọc được phiên bản git: {output}',

    // commit / log
    'err.empty_commit_message': 'Nội dung commit trống',
    'err.log_parse': 'Không đọc được lịch sử commit ({fields} trường)',
    'err.log_bad_time': 'Thời gian commit không hợp lệ: {value}',
    'err.commit_not_found': 'Không tìm thấy commit {hash}',
    'err.stash_no_commits': 'Chưa có commit nào nên chưa stash được — hãy commit trước',
    'err.stash_nothing': 'Không có thay đổi nào để stash',
    'err.stash_conflict': 'Có xung đột khi áp dụng stash — stash vẫn được giữ lại',
    'err.stash_dirty': 'Thay đổi cục bộ sẽ bị stash ghi đè — hãy commit hoặc hủy chúng trước (stash vẫn được giữ lại)',
    'err.stash_changed': 'Danh sách stash đã thay đổi — hãy xem lại rồi thử lại',
    'err.not_implemented': 'Chưa hỗ trợ',

    // merge / rebase / cherry-pick / revert / reset
    'err.operation_in_progress': 'Đang có thao tác {op} dở dang — hãy hoàn tất (Tiếp tục) hoặc Hủy nó trước',
    'err.ref_not_found': 'Không tìm thấy nhánh/commit "{ref}"',
    'err.merge_would_overwrite': 'Thay đổi chưa commit sẽ bị ghi đè — hãy commit hoặc stash trước',
    'err.rebase_dirty': 'Không thể rebase khi còn thay đổi chưa commit — hãy commit hoặc stash trước',
    'err.merge_commit_needs_parent': 'Commit {hash} là commit merge — chưa hỗ trợ cherry-pick/revert commit merge (cần chọn nhánh cha), hãy dùng dòng lệnh: git cherry-pick -m 1',
    'err.invalid_reset_mode': 'Kiểu reset không hợp lệ: {mode} (soft | mixed | hard)',
    'err.conflicts_remaining': 'Còn {count} tệp xung đột — hãy giải quyết và stage chúng trước khi tiếp tục',
    'err.nothing_to_continue': 'Không có thao tác nào đang dở để tiếp tục',
    'err.not_conflicted': "'{path}' không còn xung đột (có thể đã được giải quyết ở nơi khác)",
    'err.conflict_not_text': "'{path}' không gộp được dạng văn bản (nhị phân, không phải UTF-8 hoặc liên kết) — hãy chọn nguyên tệp của một phía",
    'err.conflict_file_changed': "'{path}' đã thay đổi trên đĩa kể từ lúc mở trình gộp — hãy Tải lại để xem nội dung mới; chưa có gì được ghi",
    'err.conflict_link': "Không ghi được: '{path}' nằm trong một liên kết (symlink/junction) trỏ ra ngoài repo",
    'err.invalid_side': "Phía không hợp lệ: '{side}'",
    'err.squash_conflicts': 'Squash merge dừng lại với {count} tệp xung đột — hãy giải quyết rồi commit',
    'err.tree_conflict': "'{path}' có xung đột cấu trúc (tree conflict) — hãy giải quyết trong terminal",
    'err.property_conflict': "'{path}' có xung đột thuộc tính (property) — hãy giải quyết trong terminal",
    'err.resolve_option_inapplicable': "SVN không áp dụng được lựa chọn này cho xung đột của '{path}' — hãy giải quyết trong terminal",
    'err.nothing_to_skip': 'Không có thao tác nào đang dở để bỏ qua',
    'err.nothing_to_abort': 'Không có thao tác nào đang dở để hủy',
    'err.cannot_skip_merge': 'Merge không thể bỏ qua — hãy tiếp tục hoặc hủy',
    'err.op_empty_commit': 'Commit này trở nên rỗng (thay đổi đã có sẵn) — hãy Bỏ qua nó hoặc Hủy thao tác',

    // remotes
    'err.no_upstream': 'Nhánh hiện tại chưa theo dõi nhánh remote nào',
    'err.no_remote': 'Repo chưa có remote',
    'err.invalid_ref_name': 'Tên "{name}" không hợp lệ cho nhánh/tag',
    'err.branch_not_merged': 'Nhánh "{name}" chưa được merge — xoá sẽ mất commit. Dùng xoá cưỡng bức nếu chắc chắn',
    'err.checkout_would_overwrite': 'Không thể chuyển nhánh: thay đổi chưa commit sẽ bị ghi đè. Hãy commit hoặc stash trước',
    'err.ref_exists': '"{name}" đã tồn tại',
    'err.detached_head': 'Đang ở trạng thái detached HEAD',
    'err.ambiguous_remote': "Repo có nhiều remote nhưng không có 'origin' — hãy đặt upstream cho nhánh",

    // status / discard
    'err.discard_not_untracked': "Không thể hủy: '{path}' không còn là tệp chưa theo dõi — hãy làm mới",
    'err.discard_nested_repo': "Không thể hủy: '{path}' là một repo lồng bên trong",
    'err.discard_link': "Không thể hủy: '{path}' nằm trong một liên kết (symlink/junction) trỏ ra ngoài",
    'err.invalid_path': 'Đường dẫn không hợp lệ: {path}',
    'err.path_outside_repo': 'Đường dẫn nằm ngoài repo: {path}',
    'err.path_in_git_dir': 'Không thể xóa trong .git: {path}',
    'err.path_in_admin_dir': 'Không thể xóa trong thư mục quản trị (.git/.svn): {path}',
    'err.status_parse': 'Không đọc được trạng thái repo',
    'err.nothing_selected': 'Chưa chọn tệp nào',

    // svn
    'err.svn_not_found': 'Không tìm thấy svn. Hãy cài Subversion (ví dụ TortoiseSVN kèm command line tools)',
    'err.svn_too_old': 'Phiên bản svn quá cũ ({version}); cần ≥ {required}',
    'err.svn_version_unknown': 'Không đọc được phiên bản svn: {output}',
    'err.svn_amend_unsupported': 'SVN không hỗ trợ sửa commit trước',
    'err.svn_push_unsupported': 'SVN không có push — commit được gửi thẳng lên server',
    'err.checkout_dir_not_empty': 'Thư mục đích không trống',
    'err.svn_auth_required': 'Cần đăng nhập cho {url}',
    'err.svn_cert_untrusted': 'Chứng chỉ của {url} không được tin cậy',
    'err.svn_bad_output': 'Không đọc được kết quả svn ({what})',
    'err.svn_invalid_revision': 'Revision không hợp lệ: {rev}',
    'err.svn_invalid_url': 'URL repo không hợp lệ: {url}',
    'err.svn_commit_unsafe_dir':
      "Không thể commit thư mục '{path}': nó chứa liên kết (symlink/junction) hoặc repo lồng bên trong (.git/.svn). Hãy bỏ chọn thư mục này",
    'err.svn_commit_dir_too_large':
      "Không thể commit thư mục '{path}': có hơn {limit} tệp chưa được liệt kê. Hãy thêm nó bằng svn add trên dòng lệnh",
    'err.svn_commit_needs_children':
      "Không commit được đúng các mục đã chọn: '{path}' cần commit cùng {count} mục chưa chọn ({list}). Hãy chọn thêm các mục đó hoặc bỏ chọn '{path}'. Chưa có gì được commit",
  },
  en: {
    // app
    'err.repo_not_open': 'Repository is not open',
    'err.app_not_ready': 'The app is not ready yet',
    'err.invalid_theme': 'Invalid theme (system | dark | light)',
    'err.invalid_language': 'Invalid language',
    'err.invalid_repo_kind': 'Invalid repository type: {kind}',
    'err.ambiguous_repo': '{root} contains both Git and SVN',
    'err.unsupported': "This repository type doesn't support that action",
    'err.busy': 'Another operation is running — wait for it to finish',
    'err.internal': 'Internal error',
    'err.not_repo': 'The folder is not a Git or SVN repository',
    'err.open_failed': "Couldn't open the folder {path}",
    'err.pick_folder_failed': "Couldn't open the folder picker",
    'err.settings_save_failed': "Couldn't save settings",
    'err.open_explorer_failed': "Couldn't open the file manager",
    'err.open_terminal_failed': "Couldn't open a terminal",
    'err.watch_failed': 'Auto-refresh unavailable — use Refresh',
    'err.watch_degraded': "Auto-refresh limited: a linked git folder (worktree/submodule) can't be watched — branch/commit changes may not appear on their own; use Refresh",
    'err.stale_repo': 'The repository was closed or reopened — this action belonged to the earlier session and was ignored',
    'err.changed_since_confirm': 'Files changed since you confirmed — review again',
    'err.fingerprint_failed': "Couldn't read a file to check it: {path}",
    'err.content_changed': "'{path}' changed since you selected lines — review again",
    'err.line_staging_unsupported': "Can't pick single lines of '{path}' (conflicted, a link, or not UTF-8) — act on the whole file",

    // process execution
    'err.repo_closed': 'Repository was closed',
    'err.canceled': 'Canceled',
    'err.timeout': 'Timed out',
    'err.command_failed': 'Command failed (exit code {exitCode}): {command}',

    // git binary
    'err.git_not_found': 'Git was not found. Install Git 2.30 or later from https://git-scm.com/download/win',
    'err.git_too_old': 'Git {version} is too old (2.30 or later is required). Update it from https://git-scm.com/download/win',
    'err.git_version_unreadable': "Couldn't read the Git version: {output}",

    // commit / log
    'err.empty_commit_message': 'The commit message is empty',
    'err.log_parse': "Couldn't read the commit history ({fields} fields)",
    'err.log_bad_time': 'Invalid commit time: {value}',
    'err.commit_not_found': 'Commit not found: {hash}',
    'err.stash_no_commits': 'There are no commits yet, so nothing can be stashed — commit first',
    'err.stash_nothing': 'No changes to stash',
    'err.stash_conflict': 'Applying the stash caused conflicts — the stash was kept',
    'err.stash_dirty': 'Local changes would be overwritten by the stash — commit or discard them first (the stash was kept)',
    'err.stash_changed': 'The stash list changed — review it and try again',
    'err.not_implemented': 'Not supported yet',

    // merge / rebase / cherry-pick / revert / reset
    'err.operation_in_progress': 'A {op} is in progress — finish it (Continue) or Abort it first',
    'err.ref_not_found': 'Branch or commit "{ref}" not found',
    'err.merge_would_overwrite': 'Uncommitted changes would be overwritten — commit or stash them first',
    'err.rebase_dirty': "Can't rebase with uncommitted changes — commit or stash them first",
    'err.merge_commit_needs_parent': 'Commit {hash} is a merge commit — cherry-picking/reverting merge commits (choosing a parent) is not supported yet; use the command line: git cherry-pick -m 1',
    'err.invalid_reset_mode': 'Invalid reset mode: {mode} (soft | mixed | hard)',
    'err.conflicts_remaining': '{count} conflicted file(s) left — resolve and stage them before continuing',
    'err.nothing_to_continue': 'No operation in progress to continue',
    'err.not_conflicted': "'{path}' is no longer conflicted (it may have been resolved elsewhere)",
    'err.conflict_not_text': "'{path}' can't be merged as text (binary, not UTF-8 or a link) — take one side's whole file",
    'err.conflict_file_changed': "'{path}' changed on disk since the merge editor loaded it — Reload to see the new content; nothing was written",
    'err.conflict_link': "Can't write: '{path}' is inside a link (symlink/junction) that points outside the repository",
    'err.invalid_side': "Invalid side: '{side}'",
    'err.squash_conflicts': 'The squash merge stopped with {count} conflicted file(s) — resolve them, then commit',
    'err.tree_conflict': "'{path}' has a tree conflict — resolve it in a terminal",
    'err.property_conflict': "'{path}' has a property conflict — resolve it in a terminal",
    'err.resolve_option_inapplicable': "SVN can't apply this choice to the conflict of '{path}' — resolve it in a terminal",
    'err.nothing_to_skip': 'No operation in progress to skip',
    'err.nothing_to_abort': 'No operation in progress to abort',
    'err.cannot_skip_merge': "A merge can't be skipped — continue or abort it",
    'err.op_empty_commit': 'This commit became empty (its changes are already there) — Skip it or Abort the operation',

    // remotes
    'err.no_upstream': "The current branch isn't tracking a remote branch",
    'err.no_remote': 'This repository has no remote',
    'err.invalid_ref_name': '"{name}" is not a valid branch/tag name',
    'err.branch_not_merged': 'Branch "{name}" is not merged — deleting it would lose commits. Force delete if you are sure',
    'err.checkout_would_overwrite': 'Cannot switch: uncommitted changes would be overwritten. Commit or stash first',
    'err.ref_exists': '"{name}" already exists',
    'err.detached_head': 'HEAD is detached',
    'err.ambiguous_remote': "The repository has several remotes but no 'origin' — set an upstream for the branch",

    // status / discard
    'err.discard_not_untracked': "Can't discard: '{path}' is no longer untracked — refresh and try again",
    'err.discard_nested_repo': "Can't discard: '{path}' is a nested repository",
    'err.discard_link': "Can't discard: '{path}' is inside a link (symlink/junction) that points elsewhere",
    'err.invalid_path': 'Invalid path: {path}',
    'err.path_outside_repo': 'Path is outside the repository: {path}',
    'err.path_in_git_dir': "Can't delete inside .git: {path}",
    'err.path_in_admin_dir': "Can't delete inside the admin folder (.git/.svn): {path}",
    'err.status_parse': "Couldn't read the repository status",
    'err.nothing_selected': 'No files selected',

    // svn
    'err.svn_not_found': 'svn was not found. Install Subversion (e.g. TortoiseSVN with the command line tools)',
    'err.svn_too_old': 'svn {version} is too old ({required} or later is required)',
    'err.svn_version_unknown': "Couldn't read the svn version: {output}",
    'err.svn_amend_unsupported': "SVN can't amend a commit",
    'err.svn_push_unsupported': 'SVN has no push — commits go straight to the server',
    'err.checkout_dir_not_empty': 'The target folder is not empty',
    'err.svn_auth_required': 'Sign-in required for {url}',
    'err.svn_cert_untrusted': 'The certificate of {url} is not trusted',
    'err.svn_bad_output': "Couldn't read svn output ({what})",
    'err.svn_invalid_revision': 'Invalid revision: {rev}',
    'err.svn_invalid_url': 'Invalid repository URL: {url}',
    'err.svn_commit_unsafe_dir':
      "Can't commit folder '{path}': it contains a link (symlink/junction) or a nested repository (.git/.svn). Unmark it",
    'err.svn_commit_dir_too_large':
      "Can't commit folder '{path}': it has more than {limit} files that were not listed. Add it with svn add on the command line",
    'err.svn_commit_needs_children':
      "Can't commit exactly the selected items: '{path}' must be committed together with {count} unselected item(s) ({list}). Select them too or unmark '{path}'. Nothing was committed",
  },
}

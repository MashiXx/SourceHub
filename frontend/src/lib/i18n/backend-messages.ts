// Vietnamese backend error text → English (see translateError in index.svelte.ts).
// - Exact keys match the whole message.
// - Keys ending in "…" match as prefixes; the rest of the message is appended to the English text.
// - Keys with {0}, {1}… placeholders match the whole message with variable parts anywhere;
//   the English text reuses the same placeholders.
// Sources: Go errors.New / fmt.Errorf in internal/ (app, detect, execx, vcs/git).
export const backendMessages: Record<string, string> = {
  // internal/app
  'repo chưa mở': 'Repository is not open',
  'SVN sẽ được hỗ trợ ở phiên bản sau': 'SVN will be supported in a later version',
  'ứng dụng chưa sẵn sàng': 'The app is not ready yet',
  'giao diện không hợp lệ (system | dark | light)': 'Invalid theme (system | dark | light)',
  'ngôn ngữ không hợp lệ': 'Invalid language',
  'loại repo không hợp lệ: …': 'Invalid repository type: …',
  'lỗi nội bộ: …': 'Internal error: …',

  // internal/detect
  'thư mục không phải repo Git hoặc SVN': 'The folder is not a Git or SVN repository',

  // internal/execx
  'repo đã đóng': 'Repository was closed',
  'quá thời gian chờ': 'Timed out',
  'đã hủy': 'Canceled',
  'lệnh thất bại (mã {0}): {1}': 'Command failed (exit code {0}): {1}',

  // internal/vcs/git — git binary
  'không tìm thấy git. Hãy cài Git ≥ 2.30 từ https://git-scm.com/download/win…':
    'Git was not found. Install Git 2.30 or later from https://git-scm.com/download/win…',
  'phiên bản git quá cũ (cần ≥ 2.30). Hãy cập nhật từ https://git-scm.com/download/win':
    'Git is too old (2.30 or later is required). Update it from https://git-scm.com/download/win',
  'không đọc được phiên bản git: …': "Couldn't read the Git version: …",

  // internal/vcs/git — commit/log
  'Nội dung commit trống': 'The commit message is empty',
  'không đọc được lịch sử commit ({0} trường)': "Couldn't read the commit history ({0} fields)",
  'thời gian commit không hợp lệ: …': 'Invalid commit time: …',
  'không tìm thấy commit …': 'Commit not found: …',

  // internal/vcs/git — remotes
  'Nhánh hiện tại chưa theo dõi nhánh remote nào': "The current branch isn't tracking a remote branch",
  'Repo chưa có remote': 'This repository has no remote',
  'Đang ở trạng thái detached HEAD': 'HEAD is detached',
  "Repo có nhiều remote nhưng không có 'origin' — hãy đặt upstream cho nhánh":
    "The repository has several remotes but no 'origin' — set an upstream for the branch",
  'chưa hỗ trợ': 'Not supported yet',

  // internal/vcs/git — status/discard
  "không thể hủy: '{0}' không còn là tệp chưa theo dõi — hãy làm mới":
    "Can't discard: '{0}' is no longer untracked — refresh and try again",
  "không thể hủy: '{0}' là một repo Git lồng bên trong": "Can't discard: '{0}' is a nested Git repository",
  'đường dẫn không hợp lệ: …': 'Invalid path: …',
  'đường dẫn nằm ngoài repo: …': 'Path is outside the repository: …',
  'không thể xóa trong .git: …': "Can't delete inside .git: …",
  'status: bản ghi không hợp lệ: …': 'status: invalid record: …',
  'status: bản ghi không rõ: …': 'status: unknown record: …',
  'status: branch.ab không hợp lệ: …': 'status: invalid branch.ab: …',

  // dev-mock only (frontend fake backend)
  'Thư mục này không phải repo Git': 'This folder is not a Git repository',
}

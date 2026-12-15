package git

import "sourcehub/internal/fsx"

// isLink and removeTree are the shared link-aware helpers (see internal/fsx).
func isLink(p string) (bool, error) { return fsx.IsLink(p) }

func removeTree(p string) error { return fsx.RemoveTree(p) }

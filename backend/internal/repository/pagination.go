package repository

// BoardCursor points at the last board of a page. Keyset pagination is used
// instead of OFFSET so a board created while paging cannot shift the window.
type BoardPage struct {
	Limit int
	After *BoardCursor
}

type BoardCursor struct {
	CreatedAtUnix int64
	ID            uint
}

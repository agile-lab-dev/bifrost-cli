package runtime

// TabNoticeLevel controls how transient tab bar notices are styled.
type TabNoticeLevel int

// Tab bar notice levels.
const (
	TabNoticeInfo TabNoticeLevel = iota
	TabNoticeError
)

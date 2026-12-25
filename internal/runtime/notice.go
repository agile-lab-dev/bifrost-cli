package runtime

// TabNoticeLevel controls how transient tab bar notices are styled.
type TabNoticeLevel int

const (
	TabNoticeInfo TabNoticeLevel = iota
	TabNoticeError
)

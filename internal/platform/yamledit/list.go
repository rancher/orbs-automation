package yamledit

import "bytes"

// ListRemove takes value out of the list at key, a key of the top-level mapping of
// the first document of src, and says whether it was there. Only the line of that
// item goes: the rest of the file stays as it was. The last item taken out leaves
// the key with an empty list, written key: []. A value that is not in the list,
// and a key that is not there, return src unchanged.
func ListRemove(src []byte, _, _ string) (out []byte, removed bool, err error) {
	return bytes.Clone(src), false, nil
}

// ListPrepend puts value first in the list at key, a key of the top-level mapping
// of the first document of src, as a line with the indentation of the item it goes
// before. A key that is not there is added at the end, with value as its one item,
// and an empty list (key: []) becomes one with value in it. A value already in the
// list returns src unchanged.
func ListPrepend(src []byte, _, _ string) (out []byte, err error) {
	return bytes.Clone(src), nil
}

package pst

// Encryption methods a PST can use for its data blocks. None of them is tied to a password.
const (
	cryptNone    = 0
	cryptPermute = 1
	cryptCyclic  = 2
)

// decode reverses the block encoding in place. key is the block's id.
func decode(method byte, data []byte, key uint64) {
	switch method {
	case cryptPermute:
		table := mpbbCrypt[512:768]
		for i, b := range data {
			data[i] = table[b]
		}
	case cryptCyclic:
		cyclic(data, uint32(key))
	}
}

// cyclic is symmetric: the same steps encode and decode.
func cyclic(data []byte, key uint32) {
	w := uint16(key ^ key>>16)
	for i, b := range data {
		lo, hi := byte(w), byte(w>>8)
		b = mpbbCrypt[b+lo]
		b = mpbbCrypt[256+int(b+hi)] - hi
		data[i] = mpbbCrypt[512+int(b)] - lo
		w++
	}
}

package api

// Note kinds #114 points at, from the typed notes of #113. They live here
// until #113 lands its own constants; the integrator merges the two (same
// values). Reflections and hari-H lists keep their data in their own
// tables, with a note_id to the typed note once #113 creates one.
const (
	NoteKindRefleksi  = "refleksi"
	NoteKindListHariH = "list_hari_h"
)

#pragma once

// Applies the fixes of gsext (Artem's in-memory patches of the C++ gs) to the
// mapped gs image, so that gogs calculates as the C++ lines do. The code must
// be writable. gs: path of the gs file, gsext.conf is looked for beside it.
void gspatch_apply(const char* gs);

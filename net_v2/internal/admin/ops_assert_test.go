package admin

import "samnet/internal/ctrl"

// The "Операції" page needs these methods from ctrl.
var _ OpsCtrl = (*ctrl.Server)(nil)
var _ WorldViews = (*ctrl.Server)(nil)

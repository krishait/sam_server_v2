package gnetsrv

// RPCResponseHandler is optional on a Dispatcher: RPC responses (request bit
// clear) that arrive on a session go to HandleRPCResponse instead of being
// dropped. gamedb uses it for the RPCs it calls on ctrl (CtrlVipLevelChange).
type RPCResponseHandler interface {
	HandleRPCResponse(s Session, ptype uint32, xid uint32, body []byte)
}

package agentrun

type console interface {
	Read(p []byte) (int, error)
	Write(p []byte) (int, error)
	Resize(cols, rows uint16) error
	Wait() error
	Kill() error
	Close() error
}

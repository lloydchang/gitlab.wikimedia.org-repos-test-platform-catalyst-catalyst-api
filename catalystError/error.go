package catalystError

type ClientError interface {
	error
	clientError()
}

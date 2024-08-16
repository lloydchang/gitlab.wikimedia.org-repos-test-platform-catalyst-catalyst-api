package catalystError

type ClientError interface {
	error
	clientError()
}

type ServerError interface {
	error
	serverError()
}

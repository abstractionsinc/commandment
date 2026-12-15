package shelltest

import (
	"context"
	"path/filepath"

	"github.com/abstractionsinc/commandment/cli"
)

const responseFileReadSubject = "read completion response file"

func loadResponseFile(ctx context.Context, request cli.ResponseFileRequest) (cli.ResponseFile, error) {
	if cause := context.Cause(ctx); cause != nil {
		failure := responseFileError{
			cause: cause,
		}
		return cli.ResponseFile{}, failure
	}
	path := request.Path
	if !filepath.IsAbs(path) {
		path = filepath.Join(request.Base, path)
	}
	absolute, err := filepath.Abs(path)
	if err != nil {
		failure := responseFileError{
			path:  path,
			cause: err,
		}
		return cli.ResponseFile{}, failure
	}
	path = absolute
	data, err := readResponseFile(ctx, path)
	if err != nil {
		failure := responseFileError{
			path:  path,
			cause: err,
		}
		return cli.ResponseFile{}, failure
	}
	if cause := context.Cause(ctx); cause != nil {
		failure := responseFileError{
			cause: cause,
		}
		return cli.ResponseFile{}, failure
	}
	directory := filepath.Dir(path)
	result := cli.ResponseFile{
		Key:         path,
		Location:    path,
		IncludeBase: directory,
		Content:     data,
	}
	return result, nil
}

type responseFileError struct {
	path  string
	cause error
}

func (e responseFileError) Error() string {
	return failureText(responseFileReadSubject, e.path, e.cause)
}

func (e responseFileError) Unwrap() error { return e.cause }

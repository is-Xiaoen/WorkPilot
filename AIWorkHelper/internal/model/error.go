package model

import (
	"errors"

	"go.mongodb.org/mongo-driver/mongo"
)

var (
	ErrNotFound           = mongo.ErrNoDocuments
	ErrInvalidObjectId    = errors.New("invalid objectId")
	ErrNotUser            = errors.New("查询不到该用户")
	ErrDepartmentNotFound = errors.New("查询不到该部门")
)

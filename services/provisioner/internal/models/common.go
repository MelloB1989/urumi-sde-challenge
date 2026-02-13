package models

import "github.com/dgrijalva/jwt-go"

type Claims struct {
	UserID string    `json:"uid"`
	Email  string    `json:"email"`
	Name   string    `json:"name"`
	Role   UserRoles `json:"role"`
	jwt.StandardClaims
}

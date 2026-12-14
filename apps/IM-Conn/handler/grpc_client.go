package handler

import (
	"fmt"
	"os"

	"github.com/mangenotwork/extras/apps/IM-Conn/proto"
	"github.com/mangenotwork/extras/common/grpc"
	"github.com/mangenotwork/extras/common/logger"
)

// imUserGRPCAddr IM-User 服务的 grpc 地址, 容器部署时可用环境变量覆盖
func imUserGRPCAddr() string {
	if v := os.Getenv("IM_USER_GRPC_ADDR"); v != "" {
		return v
	}
	return "192.168.0.9:29128"
}

func AuthToken(token string) (string, error) {
	client, err := grpc.NewClient(grpc.ClientArg{
		ServiceAddr: imUserGRPCAddr(),
		ServiceName: "IM-User",
	})
	if err != nil {
		logger.Error(err)
		return "", err
	}
	conn, ctx, err := client.Conn()
	logger.Info("conn = ", conn)
	defer conn.Close()
	if err != nil {
		return "", err
	}

	c := proto.NewIMUserRPCClient(conn)
	r, err := c.Authentication(ctx, &proto.AuthReq{
		Token: token,
	})
	logger.Info("AuthToken --> ", r, err)
	if err != nil {
		return "", err
	}
	if r.State != 1 {
		return "", fmt.Errorf("身份验证失败")
	}
	return r.Uid, nil
}

func Login(account, password string) (string, string, error) {
	client, err := grpc.NewClient(grpc.ClientArg{
		ServiceAddr: imUserGRPCAddr(),
		ServiceName: "IM-User",
	})
	if err != nil {
		logger.Error(err)
		return "", "", err
	}
	conn, ctx, err := client.Conn()
	logger.Info("conn = ", conn)
	defer conn.Close()
	if err != nil {
		return "", "", err
	}

	c := proto.NewIMUserRPCClient(conn)
	r, err := c.Login(ctx, &proto.LoginReq{
		Account:  account,
		Password: password,
	})
	logger.Info("Login --> ", r, err)
	if err != nil {
		return "", "", err
	}
	if r.State != 1 {
		return "", "", fmt.Errorf("身份验证失败")
	}
	return r.Uid, r.Token, nil
}

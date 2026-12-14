package main

import (
	"os"
	"os/signal"

	"github.com/mangenotwork/extras/apps/ServiceTable/engine"
	"github.com/mangenotwork/extras/apps/ServiceTable/raft"
	"github.com/mangenotwork/extras/apps/ServiceTable/service"
	"github.com/mangenotwork/extras/common/conf"
	"github.com/mangenotwork/extras/common/logger"
	"github.com/mangenotwork/extras/common/sysutil"
	"github.com/mangenotwork/extras/common/utils"
)

func main(){
	conf.InitConf()
	logger.InitLogger()

	logger.Info(utils.Logo)
	logger.Info("Starting img helper http server")

	engine.StartJobServer()

	if conf.Arg.HttpServer.Open {
		engine.StartHttp()
	}

	if conf.Arg.GrpcServer.Open {
		engine.StartRpcServer()
	}

	service.InitRaft()
	go func() {
		raft.StartCluster()
	}()


	ch := make(chan os.Signal, 1)
	signal.Notify(ch, sysutil.ExitSignals()...)
	select {
	case s := <-ch:
		// TODO 通知退出
		logger.Info("通知退出....")
		os.Exit(sysutil.ExitCode(s))
	}
}




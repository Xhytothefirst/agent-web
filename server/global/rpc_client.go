package global

import (
	pb "agent-web/server/pb/protos"
	"log"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

var AgentClient pb.AgentCallerClient

func InitRpcClient() {
	conn, err := grpc.NewClient(
		"localhost:50051",
		grpc.WithTransportCredentials(insecure.NewCredentials()),
	)
	if err != nil {
		log.Fatalf("创建客户端连接失败: %v", err)
	}

	AgentClient = pb.NewAgentCallerClient(conn)
}

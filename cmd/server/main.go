package main

import (
	"context"
	"log"
	"net"
	"sync"
	"time"

	pb "media-service/proto"

	"github.com/google/uuid"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/reflection"
	"google.golang.org/grpc/status"
)

const addr = ":50051"

type job struct {
	ID              string
	ClientID        string
	Filename        string
	Format          pb.MediaFormat
	Quality         int32
	Status          string
	ProgressPercent int32
	CreatedAt       int64
	CompletedAt     int64
}

type mediaServer struct {
	pb.UnimplementedMediaServiceServer

	mu   sync.RWMutex
	jobs map[string]*job
}

func newMediaServer() *mediaServer {
	return &mediaServer{jobs: make(map[string]*job)}
}

func (s *mediaServer) SubmitJob(ctx context.Context, req *pb.ProcessMediaRequest) (*pb.JobResponse, error) {
	if req.GetClientId() == "" || req.GetFilename() == "" {
		return nil, status.Error(codes.InvalidArgument, "client_id and filename are required")
	}
	if req.GetTargetFormat() == pb.MediaFormat_MEDIA_FORMAT_UNSPECIFIED {
		return nil, status.Error(codes.InvalidArgument, "target_format must be specified")
	}
	if q := req.GetQualityLevel(); q < 1 || q > 100 {
		return nil, status.Errorf(codes.InvalidArgument, "quality_level must be in range 1..100, got %d", q)
	}

	j := &job{
		ID:        uuid.NewString(),
		ClientID:  req.GetClientId(),
		Filename:  req.GetFilename(),
		Format:    req.GetTargetFormat(),
		Quality:   req.GetQualityLevel(),
		Status:    "QUEUED",
		CreatedAt: time.Now().Unix(),
	}

	s.mu.Lock()
	s.jobs[j.ID] = j
	s.mu.Unlock()

	log.Printf("[SubmitJob] %s: %s -> %s (quality=%d) від %s",
		j.ID, j.Filename, j.Format, j.Quality, j.ClientID)

	return &pb.JobResponse{JobId: j.ID, Status: j.Status, CreatedAt: j.CreatedAt}, nil
}

func (s *mediaServer) GetJobStatus(ctx context.Context, req *pb.GetJobStatusRequest) (*pb.JobStatusResponse, error) {
	s.mu.RLock()
	j, ok := s.jobs[req.GetJobId()]
	var resp *pb.JobStatusResponse
	if ok {
		resp = &pb.JobStatusResponse{
			JobId:           j.ID,
			Status:          j.Status,
			ProgressPercent: j.ProgressPercent,
			CompletedAt:     j.CompletedAt,
		}
	}
	s.mu.RUnlock()

	if !ok {
		log.Printf("[GetJobStatus] Завдання %q не знайдено", req.GetJobId())
		return nil, status.Errorf(codes.NotFound, "job %q not found", req.GetJobId())
	}
	log.Printf("[GetJobStatus] %s: %s (%d%%)", resp.JobId, resp.Status, resp.ProgressPercent)
	return resp, nil
}

func main() {
	lis, err := net.Listen("tcp", addr)
	if err != nil {
		log.Fatalf("[СЕРВЕР] Не вдалося відкрити порт %s: %v", addr, err)
	}

	srv := grpc.NewServer()
	pb.RegisterMediaServiceServer(srv, newMediaServer())
	reflection.Register(srv) 

	log.Printf("[СЕРВЕР] Media Processing gRPC-сервер слухає %s", addr)
	if err := srv.Serve(lis); err != nil {
		log.Fatal(err)
	}
}

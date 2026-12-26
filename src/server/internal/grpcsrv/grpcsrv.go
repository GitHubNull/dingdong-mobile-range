// Package grpcsrv implements the dd.range.v1.Range gRPC service and health service.
package grpcsrv

import (
	"context"
	"fmt"
	"io"
	"time"

	"dingdong-mobile-range/server/gen/rangev1"
	"google.golang.org/grpc"
	"google.golang.org/grpc/health"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/peer"
)

// Server implements rangev1.RangeServer.
type Server struct {
	rangev1.UnimplementedRangeServer
}

// NewServer builds a grpc.Server with Range and standard health services registered.
func NewServer(opts ...grpc.ServerOption) *grpc.Server {
	s := grpc.NewServer(opts...)
	healthSrv := health.NewServer()
	healthSrv.SetServingStatus("", healthpb.HealthCheckResponse_SERVING)
	healthSrv.SetServingStatus("dd.range.v1.Range", healthpb.HealthCheckResponse_SERVING)
	healthpb.RegisterHealthServer(s, healthSrv)
	rangev1.RegisterRangeServer(s, &Server{})
	return s
}

// Echo returns the request message, peer address, merged metadata and server time.
func (s *Server) Echo(ctx context.Context, req *rangev1.EchoRequest) (*rangev1.EchoReply, error) {
	md := make(map[string]string)
	if incoming, ok := metadata.FromIncomingContext(ctx); ok {
		for k, vals := range incoming {
			if len(vals) > 0 {
				md[k] = vals[0]
			}
		}
	}
	for k, v := range req.GetMetadata() {
		md[k] = v
	}
	md["server"] = "dingdong-mobile-range"
	peerAddr := ""
	if p, ok := peer.FromContext(ctx); ok && p.Addr != nil {
		peerAddr = p.Addr.String()
	}
	return &rangev1.EchoReply{
		Message:        req.GetMessage(),
		Peer:           peerAddr,
		Metadata:       md,
		ReceivedUnixMs: time.Now().UnixMilli(),
	}, nil
}

// ServerStream pushes count chunks at interval_ms spacing.
func (s *Server) ServerStream(req *rangev1.StreamRequest, stream grpc.ServerStreamingServer[rangev1.StreamChunk]) error {
	count := req.GetCount()
	interval := time.Duration(req.GetIntervalMs()) * time.Millisecond
	for i := int32(1); i <= count; i++ {
		if i > 1 && interval > 0 {
			timer := time.NewTimer(interval)
			select {
			case <-stream.Context().Done():
				timer.Stop()
				return stream.Context().Err()
			case <-timer.C:
			}
		}
		chunk := &rangev1.StreamChunk{
			Seq:             i,
			Payload:         fmt.Sprintf("%s#%d", req.GetPrefix(), i),
			TimestampUnixMs: time.Now().UnixMilli(),
		}
		if err := stream.Send(chunk); err != nil {
			return err
		}
	}
	return nil
}

// ClientStream consumes all client chunks and returns count and payload byte total.
func (s *Server) ClientStream(stream grpc.ClientStreamingServer[rangev1.StreamChunk, rangev1.StreamSummary]) error {
	var received int32
	var totalBytes int64
	for {
		chunk, err := stream.Recv()
		if err == io.EOF {
			return stream.SendAndClose(&rangev1.StreamSummary{Received: received, TotalBytes: totalBytes})
		}
		if err != nil {
			return err
		}
		received++
		totalBytes += int64(len(chunk.GetPayload()))
	}
}

// BidiStream echoes each chunk back immediately with unchanged seq and payload.
func (s *Server) BidiStream(stream grpc.BidiStreamingServer[rangev1.StreamChunk, rangev1.StreamChunk]) error {
	for {
		chunk, err := stream.Recv()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		if err := stream.Send(chunk); err != nil {
			return err
		}
	}
}

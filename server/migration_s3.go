package main
import (
 "context"
 "os"
 "github.com/aws/aws-sdk-go-v2/aws"
 "github.com/aws/aws-sdk-go-v2/service/s3"
)
func (b backend) putNew(ctx context.Context,key string,f staged)(string,error){
 in,e:=os.Open(f.path);if e!=nil{return "",e};defer in.Close()
 _,e=b.s3client().PutObject(ctx,&s3.PutObjectInput{Bucket:aws.String(b.Config.Bucket),Key:aws.String(b.objectKey(key)),Body:in,ContentLength:aws.Int64(f.size),ContentType:aws.String(f.mime),IfNoneMatch:aws.String("*")});return "",e
}

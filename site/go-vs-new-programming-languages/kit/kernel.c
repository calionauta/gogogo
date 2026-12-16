#include <stdio.h>
#include <stdint.h>
#include <stdlib.h>
int main(){volatile uint64_t N=100000000;uint64_t n=N,x=1,a=0;while(n--){x=x*48271%2147483647;a=(a+x)%1000000007;}printf("%llu\n",(unsigned long long)a);}

package response

import "strconv"

func ETag(version int) string {
 return strconv.Quote(strconv.Itoa(version))
}

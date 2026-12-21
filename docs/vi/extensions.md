---
title: Viết PHP extension bằng Go với FrankenPHP
description: Xây dựng PHP extension bằng Go với FrankenPHP, sử dụng trình sinh mã extension (extension generator), API chuyển đổi kiểu giữa PHP/Go và hỗ trợ goroutine.
---

# Viết PHP extension bằng Go

Với FrankenPHP, bạn có thể **viết các PHP extension bằng Go**, cho phép tạo ra các **hàm gốc (native function) hiệu năng cao** có thể gọi trực tiếp từ PHP. Ứng dụng của bạn có thể tận dụng mọi thư viện Go hiện có hoặc tự viết, cũng như mô hình xử lý đồng thời nổi tiếng với **goroutine ngay từ mã nguồn PHP**.

Thông thường, việc viết PHP extension được thực hiện bằng C, nhưng bạn cũng có thể viết bằng các ngôn ngữ khác với thêm một chút công đoạn. PHP extension cho phép bạn tận dụng sức mạnh của các ngôn ngữ cấp thấp để mở rộng tính năng cho PHP, chẳng hạn bổ sung hàm gốc hoặc tối ưu hóa các tác vụ chuyên biệt.

Nhờ các Caddy module, bạn có thể viết PHP extension bằng Go và tích hợp chúng vào FrankenPHP một cách rất nhanh chóng.

## Hai hướng tiếp cận

FrankenPHP cung cấp hai cách để tạo PHP extension bằng Go:

1. **Sử dụng trình sinh mã extension (Extension Generator)** - Cách được khuyến nghị, tự động sinh toàn bộ mã khung (boilerplate) cần thiết cho hầu hết trường hợp sử dụng để bạn tập trung vào việc viết mã Go
2. **Triển khai thủ công (Manual Implementation)** - Toàn quyền kiểm soát cấu trúc extension cho các trường hợp nâng cao

Chúng ta sẽ bắt đầu với hướng tiếp cận dùng trình sinh mã vì đây là cách dễ khởi đầu nhất, sau đó trình bày cách triển khai thủ công cho những ai cần kiểm soát hoàn toàn.

## Sử dụng trình sinh mã extension

FrankenPHP đi kèm sẵn một công cụ giúp bạn **tạo PHP extension** chỉ bằng Go. **Không cần viết mã C** hay thao tác trực tiếp với CGO: FrankenPHP còn cung cấp một **public types API** giúp bạn viết extension bằng Go mà không phải bận tâm về việc **chuyển đổi kiểu dữ liệu giữa PHP/C và Go**.

> [!TIP]
> Nếu bạn muốn hiểu rõ cách viết extension bằng Go từ đầu, hãy đọc mục triển khai thủ công bên dưới để xem cách viết một PHP extension bằng Go mà không cần dùng trình sinh mã.

Lưu ý rằng công cụ này **không phải là trình sinh extension đầy đủ mọi tính năng**. Nó được thiết kế để giúp bạn viết các extension đơn giản bằng Go, nhưng không cung cấp những tính năng nâng cao nhất của PHP extension. Nếu bạn cần viết một extension **phức tạp và tối ưu sâu hơn**, bạn có thể cần viết thêm mã C hoặc dùng trực tiếp CGO.

### Điều kiện tiên quyết

Tương tự phần triển khai thủ công bên dưới, bạn cần [tải mã nguồn PHP](https://www.php.net/downloads.php) và tạo một Go module mới.

#### Tạo module mới và tải mã nguồn PHP

Bước đầu tiên để viết PHP extension bằng Go là tạo một Go module mới bằng lệnh sau:

```console
go mod init example.com/example
```

Bước thứ hai là [tải mã nguồn PHP](https://www.php.net/downloads.php) cho các bước kế tiếp. Sau khi tải về, hãy giải nén vào một thư mục tùy chọn, không nằm bên trong Go module của bạn:

```console
tar xf php-*
```

### Viết extension

Mọi thứ đã sẵn sàng để viết hàm gốc đầu tiên bằng Go. Tạo một tệp mới tên là `stringext.go`. Hàm đầu tiên của chúng ta sẽ nhận một chuỗi làm tham số, số lần lặp lại chuỗi đó, một giá trị boolean cho biết có đảo ngược chuỗi hay không, và trả về chuỗi kết quả:

```go
// stringext.go
package example

// #include <Zend/zend_types.h>
import "C"
import (
    "strings"
	"unsafe"

	"github.com/dunglas/frankenphp"
)

//export_php:function repeat_this(string $str, int $count, bool $reverse): string
func repeat_this(s *C.zend_string, count int64, reverse bool) unsafe.Pointer {
    str := frankenphp.GoString(unsafe.Pointer(s))

    result := strings.Repeat(str, int(count))
    if reverse {
        runes := []rune(result)
        for i, j := 0, len(runes)-1; i < j; i, j = i+1, j-1 {
            runes[i], runes[j] = runes[j], runes[i]
        }
        result = string(runes)
    }

    return frankenphp.PHPString(result, false)
}
```

Có hai điểm quan trọng cần lưu ý ở đây:

- Chú thích chỉ thị `//export_php:function` định nghĩa chữ ký hàm trong PHP. Nhờ đó trình sinh mã biết cách tạo hàm PHP với đúng tham số và kiểu trả về.
- Hàm phải trả về `unsafe.Pointer`. FrankenPHP cung cấp sẵn API giúp bạn chuyển đổi kiểu dữ liệu giữa C và Go.

Điểm đầu tiên khá rõ ràng, còn điểm thứ hai có thể hơi khó hình dung hơn. Chúng ta sẽ đi sâu vào cơ chế chuyển đổi kiểu dữ liệu ở phần sau của hướng dẫn này.

### Sinh mã extension

Đây là lúc điều kỳ diệu diễn ra: extension của bạn có thể được sinh ra bằng lệnh sau:

```console
GEN_STUB_SCRIPT=php-src/build/gen_stub.php frankenphp extension-init my_extension.go
```

> [!NOTE]
> Đừng quên đặt biến môi trường `GEN_STUB_SCRIPT` trỏ tới đường dẫn tệp `gen_stub.php` trong mã nguồn PHP bạn đã tải ở trên. Đây chính là script `gen_stub.php` được đề cập trong mục triển khai thủ công.

Nếu mọi thứ suôn sẻ, thư mục dự án của bạn sẽ chứa các tệp sau cho extension:

- **`my_extension.go`** - Tệp mã nguồn gốc của bạn (giữ nguyên không thay đổi)
- **`my_extension_generated.go`** - Tệp được sinh ra chứa các hàm bọc CGO gọi tới hàm của bạn
- **`my_extension.stub.php`** - Tệp stub PHP hỗ trợ tự động hoàn thành trong IDE
- **`my_extension_arginfo.h`** - Thông tin tham số cho PHP
- **`my_extension.h`** - Tệp header C
- **`my_extension.c`** - Tệp triển khai C
- **`README.md`** - Tài liệu hướng dẫn

> [!IMPORTANT]
> **Tệp mã nguồn gốc của bạn (`my_extension.go`) không bao giờ bị chỉnh sửa.** Trình sinh mã tạo riêng một tệp `_generated.go` chứa các lớp bọc CGO gọi tới hàm gốc của bạn. Nhờ vậy bạn có thể quản lý phiên bản (Git) tệp mã nguồn một cách sạch sẽ mà không lo mã sinh tự động làm bẩn tệp.

### Tích hợp extension đã sinh vào FrankenPHP

Extension của chúng ta đã sẵn sàng để biên dịch và tích hợp vào FrankenPHP. Hãy tham khảo [tài liệu biên dịch từ mã nguồn](compile.md) của FrankenPHP để biết cách build FrankenPHP. Thêm module bằng cờ `--with`, trỏ tới đường dẫn module của bạn:

```console
CGO_ENABLED=1 \
XCADDY_GO_BUILD_FLAGS="-ldflags='-w -s' -tags=nobadger,nomysql,nopgx,deprecated_topic,deprecated_claim" \
CGO_CFLAGS=$(php-config --includes) \
CGO_LDFLAGS="$(php-config --ldflags) $(php-config --libs)" \
xcaddy build \
    --output frankenphp \
    --with github.com/my-account/my-module/build
```

Lưu ý rằng bạn đang trỏ tới thư mục con `/build` được tạo trong bước sinh mã. Tuy nhiên điều này không bắt buộc: bạn cũng có thể sao chép các tệp đã sinh ra thư mục chính của module và trỏ trực tiếp tới đó.

### Kiểm thử extension vừa sinh

Bạn có thể tạo một tệp PHP để kiểm thử các hàm và lớp vừa tạo. Ví dụ, tạo tệp `index.php` với nội dung sau:

```php
<?php

// Sử dụng hằng số toàn cục
var_dump(repeat_this('Hello World', 5, STR_REVERSE));

// Sử dụng hằng số của lớp
$processor = new StringProcessor();
echo $processor->process('Hello World', StringProcessor::MODE_LOWERCASE);  // "hello world"
echo $processor->process('Hello World', StringProcessor::MODE_UPPERCASE);  // "HELLO WORLD"
```

Sau khi tích hợp extension vào FrankenPHP như phần trên, bạn có thể chạy tệp kiểm thử bằng lệnh `./frankenphp php-server` và thấy extension hoạt động.

### Chuyển đổi kiểu dữ liệu (Type juggling)

Trong khi một số kiểu biến có cùng cách biểu diễn bộ nhớ giữa C/PHP và Go, nhiều kiểu khác lại đòi hỏi logic chuyển đổi để sử dụng trực tiếp. Đây có lẽ là phần khó nhất khi viết extension vì nó liên quan đến cấu trúc nội bộ của Zend Engine và cách PHP lưu trữ biến trong bộ nhớ.
Bảng dưới đây tóm tắt những gì bạn cần biết:

| Kiểu PHP           | Kiểu Go                       | Chuyển đổi trực tiếp | Hàm trợ giúp C sang Go            | Hàm trợ giúp Go sang C             | Hỗ trợ phương thức lớp |
| ------------------ | ----------------------------- | -------------------- | --------------------------------- | ---------------------------------- | ---------------------- |
| `int`              | `int64`                       | ✅                   | -                                 | -                                  | ✅                     |
| `?int`             | `*int64`                      | ✅                   | -                                 | -                                  | ✅                     |
| `float`            | `float64`                     | ✅                   | -                                 | -                                  | ✅                     |
| `?float`           | `*float64`                    | ✅                   | -                                 | -                                  | ✅                     |
| `bool`             | `bool`                        | ✅                   | -                                 | -                                  | ✅                     |
| `?bool`            | `*bool`                       | ✅                   | -                                 | -                                  | ✅                     |
| `string`/`?string` | `*C.zend_string`              | ❌                   | `frankenphp.GoString()`           | `frankenphp.PHPString()`           | ✅                     |
| `array`            | `frankenphp.AssociativeArray` | ❌                   | `frankenphp.GoAssociativeArray()` | `frankenphp.PHPAssociativeArray()` | ✅                     |
| `array`            | `map[string]any`              | ❌                   | `frankenphp.GoMap()`              | `frankenphp.PHPMap()`              | ✅                     |
| `array`            | `[]any`                       | ❌                   | `frankenphp.GoPackedArray()`      | `frankenphp.PHPPackedArray()`      | ✅                     |
| `mixed`            | `*C.zval`                     | ❌                   | `frankenphp.GoValue()`            | `frankenphp.PHPValue()`            | ✅                     |
| `callable`         | `*C.zval`                     | ❌                   | -                                 | frankenphp.CallPHPCallable()       | ✅                     |
| `object`           | `struct`                      | ❌                   | _Chưa được triển khai_            | _Chưa được triển khai_             | ❌                     |

> [!NOTE]
>
> Bảng này chưa phải danh sách cuối cùng và sẽ tiếp tục được bổ sung khi API kiểu dữ liệu của FrankenPHP hoàn thiện hơn.
>
> Riêng với phương thức của lớp (class method), hiện hỗ trợ các kiểu nguyên thủy, mảng, `mixed` và `callable`. Chưa thể dùng `object` làm tham số hoặc kiểu trả về của phương thức.

Nhìn lại đoạn mã ở mục trước, bạn sẽ thấy các hàm trợ giúp được dùng để chuyển đổi tham số đầu tiên và giá trị trả về. Tham số thứ hai và thứ ba của hàm `repeat_this()` không cần chuyển đổi vì biểu diễn bộ nhớ của các kiểu nền tảng là giống nhau giữa C và Go.

#### Làm việc với mảng (array)

FrankenPHP hỗ trợ gốc mảng PHP thông qua `frankenphp.AssociativeArray` hoặc chuyển đổi trực tiếp sang map hoặc slice.

`AssociativeArray` biểu diễn một [bảng băm (hash map)](https://en.wikipedia.org/wiki/Hash_table) gồm trường `Map: map[string]any` và trường tùy chọn `Order: []string` (khác với mảng kết hợp của PHP, map trong Go không có thứ tự).

Nếu không cần giữ thứ tự hay khóa kết hợp, bạn có thể chuyển đổi trực tiếp sang slice `[]any` hoặc map không thứ tự `map[string]any`.

**Tạo và thao tác với mảng trong Go:**

```go
// Chuyển đổi qua lại giữa mảng PHP và map/slice của Go
package example

// #include <Zend/zend_types.h>
import "C"
import (
    "unsafe"

    "github.com/dunglas/frankenphp"
)

// export_php:function process_data_ordered(array $input): array
func process_data_ordered_map(arr *C.zend_array) unsafe.Pointer {
	// Chuyển mảng kết hợp PHP sang Go và giữ nguyên thứ tự
	associativeArray, err := frankenphp.GoAssociativeArray[any](unsafe.Pointer(arr))
    if err != nil {
        // xử lý lỗi
    }

	// duyệt các phần tử theo đúng thứ tự
	for _, key := range associativeArray.Order {
		value, _ = associativeArray.Map[key]
		// xử lý key và value
	}

	// trả về một mảng có thứ tự
	// nếu 'Order' không rỗng, chỉ các cặp key-value có mặt trong 'Order' mới được giữ lại
	return frankenphp.PHPAssociativeArray[string](frankenphp.AssociativeArray[string]{
		Map: map[string]string{
			"key1": "value1",
			"key2": "value2",
		},
		Order: []string{"key1", "key2"},
	})
}

// export_php:function process_data_unordered(array $input): array
func process_data_unordered_map(arr *C.zend_array) unsafe.Pointer {
	// Chuyển mảng kết hợp PHP sang Go map mà không giữ thứ tự
	// bỏ qua thứ tự sẽ cho hiệu năng tốt hơn
	goMap, err := frankenphp.GoMap[any](unsafe.Pointer(arr))
    if err != nil {
        // xử lý lỗi
    }

	// duyệt các phần tử không theo thứ tự cụ thể
	for key, value := range goMap {
		// xử lý key và value
	}

	// trả về một mảng không thứ tự
	return frankenphp.PHPMap(map[string]string {
		"key1": "value1",
		"key2": "value2",
	})
}

// export_php:function process_data_packed(array $input): array
func process_data_packed(arr *C.zend_array) unsafe.Pointer {
	// Chuyển mảng packed (danh sách chỉ số) PHP sang Go
	goSlice, err := frankenphp.GoPackedArray(unsafe.Pointer(arr))
    if err != nil {
        // xử lý lỗi
    }

	// duyệt slice theo thứ tự
	for index, value := range goSlice {
		// xử lý index và value
	}

	// trả về một mảng packed
	return frankenphp.PHPPackedArray([]string{"value1", "value2", "value3"})
}
```

**Các đặc điểm chính khi chuyển đổi mảng:**

- **Cặp khóa-giá trị có thứ tự** - Tùy chọn bảo toàn thứ tự của mảng kết hợp
- **Tối ưu cho nhiều trường hợp** - Có thể bỏ qua thứ tự để tăng hiệu năng hoặc chuyển thẳng sang slice
- **Tự động nhận diện danh sách** - Khi chuyển sang PHP, tự động xác định mảng nên ở dạng packed list hay hashmap
- **Mảng lồng nhau (Nested Arrays)** - Mảng có thể lồng nhiều cấp và sẽ tự động chuyển đổi tất cả các kiểu hỗ trợ (`int64`, `float64`, `string`, `bool`, `nil`, `AssociativeArray`, `map[string]any`, `[]any`)
- **Chưa hỗ trợ đối tượng (Object)** - Hiện chỉ có kiểu vô hướng và mảng được dùng làm giá trị. Truyền một đối tượng sẽ trở thành giá trị `null` trong mảng PHP.

##### Các phương thức khả dụng: mảng packed và mảng kết hợp

- `frankenphp.PHPAssociativeArray(arr frankenphp.AssociativeArray) unsafe.Pointer` - Chuyển đổi thành mảng PHP có thứ tự với cặp key-value
- `frankenphp.PHPMap(arr map[string]any) unsafe.Pointer` - Chuyển map thành mảng PHP không thứ tự với cặp key-value
- `frankenphp.PHPPackedArray(slice []any) unsafe.Pointer` - Chuyển slice thành mảng packed PHP chỉ gồm chỉ số tuần tự
- `frankenphp.GoAssociativeArray(arr unsafe.Pointer, ordered bool) frankenphp.AssociativeArray` - Chuyển mảng PHP sang `AssociativeArray` có thứ tự trong Go (map kèm thứ tự)
- `frankenphp.GoMap(arr unsafe.Pointer) map[string]any` - Chuyển mảng PHP sang Go map không thứ tự
- `frankenphp.GoPackedArray(arr unsafe.Pointer) []any` - Chuyển mảng PHP sang Go slice
- `frankenphp.IsPacked(zval *C.zend_array) bool` - Kiểm tra xem mảng PHP là dạng packed (chỉ số tuần tự) hay kết hợp (cặp key-value)

### Làm việc với callable

FrankenPHP cung cấp cách tương tác với PHP callable thông qua hàm trợ giúp `frankenphp.CallPHPCallable`. Điều này cho phép bạn gọi hàm hoặc phương thức PHP ngay từ mã Go.

Để minh họa, chúng ta sẽ tự tạo hàm `array_map()` nhận vào một callable và một mảng, áp dụng callable đó cho từng phần tử của mảng rồi trả về mảng kết quả mới:

```go
// Gọi một PHP callable từ hàm extension viết bằng Go
// export_php:function my_array_map(array $data, callable $callback): array
func my_array_map(arr *C.zend_array, callback *C.zval) unsafe.Pointer {
	goSlice, err := frankenphp.GoPackedArray[any](unsafe.Pointer(arr))
	if err != nil {
		panic(err)
	}

	result := make([]any, len(goSlice))

	for index, value := range goSlice {
		result[index] = frankenphp.CallPHPCallable(unsafe.Pointer(callback), []interface{}{value})
	}

	return frankenphp.PHPPackedArray(result)
}
```

Lưu ý cách ta dùng `frankenphp.CallPHPCallable()` để gọi PHP callable được truyền vào làm tham số. Hàm này nhận con trỏ tới callable cùng mảng đối số, và trả về kết quả thực thi callable. Bạn có thể dùng cú pháp callable quen thuộc trong PHP:

```php
<?php

$result = my_array_map([1, 2, 3], function($x) { return $x * 2; });
// $result sẽ là [2, 4, 6]

$result = my_array_map(['hello', 'world'], 'strtoupper');
// $result sẽ là ['HELLO', 'WORLD']
```

### Khai báo lớp PHP gốc (native PHP class)

Trình sinh mã hỗ trợ khai báo các **lớp ẩn cấu trúc (opaque class)** dưới dạng Go struct để tạo đối tượng PHP. Bạn dùng chú thích chỉ thị `//export_php:class` để định nghĩa một lớp PHP. Ví dụ:

```go
// Khai báo một lớp PHP được hậu thuẫn bởi một Go struct
package example

//export_php:class User
type UserStruct struct {
    Name string
    Age  int
}
```

#### Lớp ẩn cấu trúc (opaque class) là gì?

**Opaque class** là các lớp mà cấu trúc nội bộ (các thuộc tính) được ẩn hoàn toàn khỏi mã PHP. Điều này có nghĩa là:

- **Không truy cập thuộc tính trực tiếp**: Bạn không thể đọc hay ghi thuộc tính trực tiếp từ PHP (`$user->name` sẽ không hoạt động)
- **Giao tiếp hoàn toàn qua phương thức** - Mọi tương tác phải thông qua các phương thức bạn định nghĩa
- **Tính đóng gói tốt hơn** - Cấu trúc dữ liệu nội bộ được kiểm soát hoàn toàn bởi mã Go
- **An toàn kiểu dữ liệu** - Không có rủi ro mã PHP làm hỏng trạng thái nội bộ bằng kiểu dữ liệu sai
- **API gọn gàng hơn** - Khuyến khích thiết kế giao diện công khai rõ ràng

Cách thiết kế này mang lại tính đóng gói tốt hơn và ngăn mã PHP vô tình làm hỏng trạng thái nội bộ của các đối tượng Go. Mọi tương tác với đối tượng đều phải đi qua các phương thức mà bạn khai báo tường minh.

#### Thêm phương thức cho lớp

Vì không thể truy cập trực tiếp thuộc tính, bạn **bắt buộc phải định nghĩa phương thức** để tương tác với các opaque class. Dùng chỉ thị `//export_php:method` để định nghĩa hành vi:

```go
// Định nghĩa các phương thức trên một lớp PHP được hậu thuẫn bởi Go
package example

// #include <Zend/zend_types.h>
import "C"
import (
    "unsafe"

    "github.com/dunglas/frankenphp"
)

//export_php:class User
type UserStruct struct {
    Name string
    Age  int
}

//export_php:method User::getName(): string
func (us *UserStruct) GetUserName() unsafe.Pointer {
    return frankenphp.PHPString(us.Name, false)
}

//export_php:method User::setAge(int $age): void
func (us *UserStruct) SetUserAge(age int64) {
    us.Age = int(age)
}

//export_php:method User::getAge(): int
func (us *UserStruct) GetUserAge() int64 {
    return int64(us.Age)
}

//export_php:method User::setNamePrefix(string $prefix = "User"): void
func (us *UserStruct) SetNamePrefix(prefix *C.zend_string) {
    us.Name = frankenphp.GoString(unsafe.Pointer(prefix)) + ": " + us.Name
}
```

#### Tham số có thể null (Nullable parameters)

Trình sinh mã hỗ trợ các tham số nullable bằng tiền tố `?` trong chữ ký PHP. Khi một tham số là nullable, nó trở thành một con trỏ trong hàm Go, cho phép bạn kiểm tra xem giá trị truyền từ PHP có phải `null` hay không:

```go
// Xử lý tham số PHP nullable trong một phương thức Go
package example

// #include <Zend/zend_types.h>
import "C"
import (
	"unsafe"

	"github.com/dunglas/frankenphp"
)

//export_php:method User::updateInfo(?string $name, ?int $age, ?bool $active): void
func (us *UserStruct) UpdateInfo(name *C.zend_string, age *int64, active *bool) {
    // Kiểm tra xem name có được truyền không (khác null)
    if name != nil {
        us.Name = frankenphp.GoString(unsafe.Pointer(name))
    }

    // Kiểm tra xem age có được truyền không (khác null)
    if age != nil {
        us.Age = int(*age)
    }

    // Kiểm tra xem active có được truyền không (khác null)
    if active != nil {
        us.Active = *active
    }
}
```

**Những điểm chính về tham số nullable:**

- **Các kiểu nguyên thủy nullable** (`?int`, `?float`, `?bool`) trở thành con trỏ (`*int64`, `*float64`, `*bool`) trong Go
- **Chuỗi nullable** (`?string`) vẫn là `*C.zend_string` nhưng có thể có giá trị `nil`
- **Kiểm tra `nil`** trước khi giải tham chiếu con trỏ
- **`null` của PHP trở thành `nil` của Go** - khi PHP truyền `null`, hàm Go của bạn sẽ nhận con trỏ `nil`

> [!WARNING]
>
> Hiện tại, phương thức của lớp có một số giới hạn sau. **Chưa hỗ trợ đối tượng (object)** làm kiểu tham số hoặc kiểu trả về. **Mảng (array) được hỗ trợ đầy đủ** cho cả tham số và kiểu trả về. Các kiểu được hỗ trợ: `string`, `int`, `float`, `bool`, `array` và `void` (cho kiểu trả về). **Kiểu tham số nullable được hỗ trợ đầy đủ** cho mọi kiểu vô hướng (`?string`, `?int`, `?float`, `?bool`).

Sau khi sinh extension, bạn có thể sử dụng lớp và các phương thức của nó trong PHP. Lưu ý rằng bạn **không thể truy cập thuộc tính trực tiếp**:

```php
<?php

$user = new User();

// ✅ Hợp lệ - sử dụng phương thức
$user->setAge(25);
echo $user->getName();           // Kết quả: (chuỗi rỗng, giá trị mặc định)
echo $user->getAge();            // Kết quả: 25
$user->setNamePrefix("Employee");

// ✅ Cũng hợp lệ - tham số nullable
$user->updateInfo("John", 30, true);        // Truyền đầy đủ tham số
$user->updateInfo("Jane", null, false);     // Age là null
$user->updateInfo(null, 25, null);          // Name và active là null

// ❌ Sẽ KHÔNG hoạt động - truy cập thuộc tính trực tiếp
// echo $user->name;             // Lỗi: Cannot access private property
// $user->age = 30;              // Lỗi: Cannot access private property
```

Thiết kế này đảm bảo mã Go kiểm soát hoàn toàn cách truy cập và thay đổi trạng thái của đối tượng, nâng cao tính đóng gói và độ an toàn kiểu dữ liệu.

### Khai báo hằng số

Trình sinh mã hỗ trợ xuất hằng số Go sang PHP bằng hai chỉ thị: `//export_php:const` cho hằng số toàn cục và `//export_php:classconst` cho hằng số của lớp. Điều này cho phép bạn dùng chung các giá trị cấu hình, mã trạng thái và các hằng số khác giữa mã Go và PHP.

#### Hằng số toàn cục

Sử dụng chỉ thị `//export_php:const` để tạo các hằng số PHP toàn cục:

```go
// Xuất hằng số PHP toàn cục từ Go
package example

//export_php:const
const MAX_CONNECTIONS = 100

//export_php:const
const API_VERSION = "1.2.3"

//export_php:const
const (
	STATUS_OK = iota
	STATUS_ERROR
)
```

> [!NOTE]
>
> Hằng số PHP sẽ lấy đúng tên của hằng số Go, vì vậy nên viết bằng chữ in hoa.

#### Hằng số của lớp

Sử dụng chỉ thị `//export_php:classconst ClassName` để tạo các hằng số thuộc về một lớp PHP cụ thể:

```go
// Xuất hằng số lớp PHP từ Go
package example

//export_php:classconst User
const STATUS_ACTIVE = 1

//export_php:classconst User
const STATUS_INACTIVE = 0

//export_php:classconst User
const ROLE_ADMIN = "admin"

//export_php:classconst Order
const (
	STATE_PENDING = iota
	STATE_PROCESSING
	STATE_COMPLETED
)
```

> [!NOTE]
>
> Giống như hằng số toàn cục, hằng số của lớp sẽ lấy đúng tên của hằng số Go.

Hằng số của lớp được truy cập qua phạm vi tên lớp trong PHP:

```php
<?php

// Hằng số toàn cục
echo MAX_CONNECTIONS;    // 100
echo API_VERSION;        // "1.2.3"

// Hằng số của lớp
echo User::STATUS_ACTIVE;    // 1
echo User::ROLE_ADMIN;       // "admin"
echo Order::STATE_PENDING;   // 0
```

Chỉ thị hỗ trợ nhiều kiểu giá trị, bao gồm chuỗi, số nguyên, boolean, số thực và hằng số `iota`. Khi dùng `iota`, trình sinh mã tự động gán các giá trị tuần tự (0, 1, 2, v.v.). Hằng số toàn cục trở thành hằng số toàn cục trong PHP, còn hằng số lớp thuộc phạm vi lớp tương ứng với mức hiển thị `public`. Với số nguyên, các ký pháp khác nhau (nhị phân, thập lục phân, bát phân) đều được hỗ trợ và giữ nguyên trong tệp stub PHP.

Bạn có thể sử dụng hằng số bình thường trong mã Go. Ví dụ, ta lấy lại hàm `repeat_this()` đã khai báo ở trên và đổi tham số cuối thành số nguyên:

```go
// Kết hợp hàm, lớp, phương thức và hằng số trong cùng một extension
package example

// #include <Zend/zend_types.h>
import "C"
import (
	"strings"
	"unsafe"

	"github.com/dunglas/frankenphp"
)

//export_php:const
const STR_REVERSE = iota

//export_php:const
const STR_NORMAL = iota

//export_php:classconst StringProcessor
const MODE_LOWERCASE = 1

//export_php:classconst StringProcessor
const MODE_UPPERCASE = 2

//export_php:function repeat_this(string $str, int $count, int $mode): string
func repeat_this(s *C.zend_string, count int64, mode int) unsafe.Pointer {
	str := frankenphp.GoString(unsafe.Pointer(s))

	result := strings.Repeat(str, int(count))
	if mode == STR_REVERSE {
		// đảo ngược chuỗi
	}

	if mode == STR_NORMAL {
		// không làm gì, chỉ minh họa cách dùng hằng số
	}

	return frankenphp.PHPString(result, false)
}

//export_php:class StringProcessor
type StringProcessorStruct struct {
	// các trường nội bộ
}

//export_php:method StringProcessor::process(string $input, int $mode): string
func (sp *StringProcessorStruct) Process(input *C.zend_string, mode int64) unsafe.Pointer {
	str := frankenphp.GoString(unsafe.Pointer(input))

	switch mode {
	case MODE_LOWERCASE:
		str = strings.ToLower(str)
	case MODE_UPPERCASE:
		str = strings.ToUpper(str)
	}

	return frankenphp.PHPString(str, false)
}
```

### Sử dụng namespace

Trình sinh mã hỗ trợ tổ chức các hàm, lớp và hằng số của PHP extension dưới một namespace bằng chỉ thị `//export_php:namespace`. Điều này giúp tránh xung đột tên và tổ chức API của extension khoa học hơn.

#### Khai báo namespace

Đặt chỉ thị `//export_php:namespace` ở đầu tệp Go để đưa toàn bộ ký hiệu được xuất vào một namespace cụ thể:

```go
// Đặt các ký hiệu được xuất dưới một namespace PHP
//export_php:namespace My\Extension
package example

import (
    "unsafe"

    "github.com/dunglas/frankenphp"
)

//export_php:function hello(): string
func hello() string {
    return "Hello from My\\Extension namespace!"
}

//export_php:class User
type UserStruct struct {
    // các trường nội bộ
}

//export_php:method User::getName(): string
func (u *UserStruct) GetName() unsafe.Pointer {
    return frankenphp.PHPString("John Doe", false)
}

//export_php:const
const STATUS_ACTIVE = 1
```

#### Sử dụng extension có namespace trong PHP

Khi một namespace được khai báo, tất cả hàm, lớp và hằng số đều nằm trong namespace đó ở PHP:

```php
<?php

echo My\Extension\hello(); // "Hello from My\Extension namespace!"

$user = new My\Extension\User();
echo $user->getName(); // "John Doe"

echo My\Extension\STATUS_ACTIVE; // 1
```

#### Các lưu ý quan trọng

- Chỉ cho phép **một** chỉ thị namespace trong mỗi tệp. Nếu tìm thấy nhiều chỉ thị namespace, trình sinh mã sẽ báo lỗi.
- Namespace áp dụng cho **toàn bộ** các ký hiệu được xuất trong tệp: hàm, lớp, phương thức và hằng số.
- Tên namespace tuân theo quy ước namespace của PHP, dùng dấu gạch chéo ngược (`\`) làm ký tự phân tách.
- Nếu không khai báo namespace, các ký hiệu sẽ được xuất vào global namespace như bình thường.

## Triển khai thủ công

Nếu bạn muốn hiểu cách hoạt động bên dưới của extension hoặc cần toàn quyền kiểm soát, bạn có thể tự viết thủ công. Hướng này cho bạn kiểm soát tuyệt đối nhưng đòi hỏi nhiều mã khung (boilerplate) hơn.

### Hàm cơ bản

Chúng ta sẽ xem cách viết một PHP extension đơn giản bằng Go định nghĩa một hàm gốc mới. Hàm này được gọi từ PHP và kích hoạt một goroutine ghi một dòng thông điệp vào log của Caddy. Hàm không nhận tham số và không trả về giá trị nào.

#### Định nghĩa hàm Go

Trong module của bạn, tạo một tệp với tên tùy ý, ví dụ `extension.go`, và thêm đoạn mã sau:

```go
// extension.go
package example

// #cgo linux CFLAGS: -D_GNU_SOURCE
// #include "extension.h"
import "C"
import (
	"log/slog"
	"unsafe"

	"github.com/dunglas/frankenphp"
)

func init() {
	frankenphp.RegisterExtension(unsafe.Pointer(&C.ext_module_entry))
}

//export go_print_something
func go_print_something() {
	go func() {
		slog.Info("Hello from a goroutine!")
	}()
}
```

Hàm `frankenphp.RegisterExtension()` đơn giản hóa quy trình đăng ký extension bằng cách xử lý logic đăng ký nội bộ với PHP. Hàm `go_print_something` dùng chỉ thị `//export` để chỉ ra rằng nó có thể được gọi từ mã C thông qua CGO.

Trong ví dụ này, hàm mới của chúng ta sẽ kích hoạt một goroutine ghi thông điệp vào log của Caddy.

#### Định nghĩa hàm PHP

Để PHP có thể gọi hàm của chúng ta, cần khai báo hàm PHP tương ứng. Tạo một tệp stub, ví dụ `extension.stub.php`, với nội dung sau:

```php
<?php
// extension.stub.php

/** @generate-class-entries */

function go_print(): void {}
```

Tệp này khai báo chữ ký của hàm `go_print()` sẽ được gọi từ PHP. Chỉ thị `@generate-class-entries` cho phép PHP tự động sinh các mục hàm cho extension.

Công đoạn này không làm thủ công mà chạy bằng script có sẵn trong mã nguồn PHP (nhớ điều chỉnh đường dẫn tới `gen_stub.php` theo vị trí mã nguồn PHP của bạn):

```bash
php ../php-src/build/gen_stub.php extension.stub.php
```

Script này sẽ sinh ra tệp `extension_arginfo.h` chứa thông tin cần thiết để PHP biết cách định nghĩa và gọi hàm của bạn.

#### Viết cầu nối giữa Go và C

Bây giờ, chúng ta cần viết cầu nối giữa Go và C. Tạo tệp `extension.h` trong thư mục module với nội dung sau:

```c
// extension.h
#ifndef _EXTENSION_H
#define _EXTENSION_H

#include <php.h>

extern zend_module_entry ext_module_entry;

#endif
```

Tiếp theo, tạo tệp `extension.c` thực hiện các bước sau:

- Nạp các tệp header của PHP;
- Khai báo hàm PHP gốc mới `go_print()`;
- Khai báo siêu dữ liệu (metadata) của extension.

Bắt đầu bằng việc nạp các header cần thiết:

```c
// extension.c
#include <php.h>
#include "extension.h"
#include "extension_arginfo.h"

// Chứa các ký hiệu được xuất từ Go
#include "_cgo_export.h"
```

Sau đó định nghĩa hàm PHP dưới dạng hàm gốc của ngôn ngữ:

```c
PHP_FUNCTION(go_print)
{
    ZEND_PARSE_PARAMETERS_NONE();

    go_print_something();
}

zend_module_entry ext_module_entry = {
    STANDARD_MODULE_HEADER,
    "ext_go",
    ext_functions, /* Functions */
    NULL,          /* MINIT */
    NULL,          /* MSHUTDOWN */
    NULL,          /* RINIT */
    NULL,          /* RSHUTDOWN */
    NULL,          /* MINFO */
    "0.1.1",
    STANDARD_MODULE_PROPERTIES
};
```

Trong trường hợp này, hàm của chúng ta không nhận tham số và không trả về gì. Nó chỉ đơn giản gọi hàm Go đã định nghĩa và xuất bằng chỉ thị `//export`.

Cuối cùng, chúng ta khai báo siêu dữ liệu của extension trong cấu trúc `zend_module_entry` như tên, phiên bản và các thuộc tính. Thông tin này cần thiết để PHP nhận diện và nạp extension. Lưu ý rằng `ext_functions` là mảng con trỏ tới các hàm PHP ta đã định nghĩa, được script `gen_stub.php` tự động sinh trong tệp `extension_arginfo.h`.

Việc đăng ký extension được hàm `RegisterExtension()` của FrankenPHP gọi trong mã Go tự động đảm nhận.

### Sử dụng nâng cao

Sau khi nắm cách tạo một PHP extension cơ bản bằng Go, chúng ta sẽ nâng cấp ví dụ phức tạp hơn: tạo một hàm PHP nhận vào một chuỗi và trả về phiên bản chữ in hoa của chuỗi đó.

#### Định nghĩa stub cho hàm PHP

Để định nghĩa hàm PHP mới, cập nhật tệp `extension.stub.php` thêm chữ ký hàm mới:

```php
<?php
// extension.stub.php

/** @generate-class-entries */

/**
 * Chuyển một chuỗi sang chữ in hoa.
 *
 * @param string $string Chuỗi cần chuyển đổi.
 * @return string Phiên bản chữ in hoa của chuỗi.
 */
function go_upper(string $string): string {}
```

> [!TIP]
> Đừng bỏ qua phần tài liệu cho các hàm của bạn! Bạn rất có thể sẽ chia sẻ tệp stub extension với các lập trình viên khác để hướng dẫn cách dùng và liệt kê các tính năng sẵn có.

Khi chạy lại script `gen_stub.php`, tệp `extension_arginfo.h` sẽ có dạng như sau:

```c
// extension_arginfo.h (được sinh tự động)
ZEND_BEGIN_ARG_WITH_RETURN_TYPE_INFO_EX(arginfo_go_upper, 0, 1, IS_STRING, 0)
    ZEND_ARG_TYPE_INFO(0, string, IS_STRING, 0)
ZEND_END_ARG_INFO()

ZEND_FUNCTION(go_upper);

static const zend_function_entry ext_functions[] = {
    ZEND_FE(go_upper, arginfo_go_upper)
    ZEND_FE_END
};
```

Ta thấy hàm `go_upper` được định nghĩa với một tham số kiểu `string` và kiểu trả về là `string`.

#### Chuyển đổi kiểu dữ liệu giữa Go và PHP/C

Hàm Go của bạn không thể nhận trực tiếp một chuỗi PHP làm tham số mà cần chuyển đổi sang chuỗi Go. May mắn là FrankenPHP cung cấp sẵn các hàm trợ giúp chuyển đổi giữa chuỗi PHP và chuỗi Go, tương tự những gì ta đã thấy ở phần trình sinh mã.

Tệp header vẫn rất đơn giản:

```c
// extension.h
#ifndef _EXTENSION_H
#define _EXTENSION_H

#include <php.h>

extern zend_module_entry ext_module_entry;

#endif
```

Bây giờ ta viết cầu nối Go–C trong tệp `extension.c`, truyền trực tiếp chuỗi PHP sang hàm Go:

```c
PHP_FUNCTION(go_upper)
{
    zend_string *str;

    ZEND_PARSE_PARAMETERS_START(1, 1)
        Z_PARAM_STR(str)
    ZEND_PARSE_PARAMETERS_END();

    zend_string *result = go_upper(str);
    RETVAL_STR(result);
}
```

Bạn có thể tìm hiểu thêm về `ZEND_PARSE_PARAMETERS_START` và phân tích tham số tại [PHP Internals Book](https://www.phpinternalsbook.com/php7/extensions_design/php_functions.html#parsing-parameters-zend-parse-parameters). Ở đây, ta báo với PHP rằng hàm nhận một tham số bắt buộc kiểu `string` dưới dạng `zend_string`, sau đó truyền trực tiếp sang hàm Go và trả về kết quả bằng `RETVAL_STR`.

Chỉ còn một bước nữa: triển khai hàm `go_upper` bằng Go.

#### Triển khai hàm Go

Hàm Go của chúng ta sẽ nhận `*C.zend_string` làm tham số, chuyển sang chuỗi Go bằng hàm trợ giúp của FrankenPHP, xử lý và trả về kết quả dưới dạng một `*C.zend_string` mới. Các hàm trợ giúp xử lý toàn bộ việc quản lý bộ nhớ và chuyển đổi phức tạp cho chúng ta.

```go
// extension.go
package example

// #include <Zend/zend_types.h>
import "C"
import (
    "unsafe"
    "strings"

    "github.com/dunglas/frankenphp"
)

//export go_upper
func go_upper(s *C.zend_string) *C.zend_string {
    str := frankenphp.GoString(unsafe.Pointer(s))

    upper := strings.ToUpper(str)

    return (*C.zend_string)(frankenphp.PHPString(upper, false))
}
```

Cách này gọn gàng và an toàn hơn nhiều so với quản lý bộ nhớ thủ công.
Các hàm trợ giúp của FrankenPHP tự động đảm nhận chuyển đổi giữa định dạng `zend_string` của PHP và chuỗi Go.
Tham số `false` trong `PHPString()` cho biết ta muốn tạo một chuỗi không bền vững (non-persistent, tự động giải phóng khi kết thúc request).

> [!TIP]
>
> Trong ví dụ này chúng ta chưa xử lý lỗi, nhưng bạn nên luôn kiểm tra con trỏ khác `nil` và dữ liệu hợp lệ trước khi sử dụng trong các hàm Go của mình.

### Tích hợp extension vào FrankenPHP

Extension của chúng ta đã sẵn sàng để biên dịch và tích hợp vào FrankenPHP. Hãy tham khảo [tài liệu biên dịch từ mã nguồn](compile.md) của FrankenPHP để biết cách build FrankenPHP. Thêm module bằng cờ `--with`, trỏ tới đường dẫn module của bạn:

```console
CGO_ENABLED=1 \
XCADDY_GO_BUILD_FLAGS="-ldflags='-w -s' -tags=nobadger,nomysql,nopgx,deprecated_topic,deprecated_claim" \
CGO_CFLAGS=$(php-config --includes) \
CGO_LDFLAGS="$(php-config --ldflags) $(php-config --libs)" \
xcaddy build \
    --output frankenphp \
    --with github.com/my-account/my-module
```

Thế là xong! Extension của bạn đã được tích hợp vào FrankenPHP và sẵn sàng sử dụng trong mã PHP.

### Kiểm thử extension của bạn

Sau khi tích hợp extension vào FrankenPHP, bạn có thể tạo một tệp `index.php` kèm các ví dụ gọi những hàm vừa triển khai:

```php
<?php

// Kiểm thử hàm cơ bản
go_print();

// Kiểm thử hàm nâng cao
echo go_upper("hello world") . "\n";
```

Bây giờ chạy FrankenPHP với tệp này bằng `./frankenphp php-server` và bạn sẽ thấy extension hoạt động.

# Page

Page 分为 Heap 和 BTree.

Page 格式为:
- Header
    - Metadata
        - Block Number 
            是文件中第几个 Block
        - Page Type 
            类型标识
        - Number of slots 
            Records 的数量
        - Free Space End 
            Free Space 的结束位置
        - Spacial Space Start 
            对应 Index Section 的起始位置
    - Slots
- Data Section
    - 从后往前存放 Records
- Index Section


## HeaderEntry

代表 Page Header 中的一个 Entry,其格式为:
- 2 bytes
    Page 中 Record 的 offset
- 2 bytes
    Page 中 Record 的 Length
- 4 bytes
    Page 中 Record 的 Flag (empty/deleted)